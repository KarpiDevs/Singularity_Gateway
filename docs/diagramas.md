# Diagramas de 2.3.3 (rehechos)

Reemplazan los de la Entrega 1 según §11.6: configuración en base con **snapshot en memoria** (no YAML) y resolución **tipo → implementación al arranque**, no por petición (§3.2).

## Arquitectura en capas

```mermaid
flowchart TB
  C[Consumidor] -->|HTTPS| LB[Balanceador · termina TLS]
  LB -->|HTTP :8080| BORDE
  OP[Operación / orquestador] -->|HTTP :9090 no publicado| ADMIN

  subgraph GW[Singularity Gateway · un proceso]
    BORDE["Borde · internal/borde<br/>límites A42 · X-Request-Id · IP confiable · traza"]
    ADMIN["Listener administrativo<br/>métricas · vitalidad · disponibilidad · estado<br/>recarga · reactivar · pprof (credencial)"]
    subgraph NUCLEO[Núcleo · no conoce tipos de fuente]
      RUTA["Ruta · árbol de segmentos"] --> AUTH["Auth local A25 · grant A11"]
      AUTH --> CUOTA["Cuota A34"] --> PARAM["Parámetros A40"]
      PARAM --> DESP["Delegación · plazo · grabador A28"]
      DESP --> ENV["Validación del envelope A18"]
      SNAP[("Snapshot inmutable<br/>atomic.Pointer")]
      GEST["Gestor de fuentes<br/>estados A21 · drenaje A24"]
    end
    CONTRATO{{"internal/contrato · solo stdlib<br/>Inicializar · Ejecutar · TraducirError · Liberar"}}
    subgraph CONECTORES[Conectores · registrados en init A8]
      ORA["oracle · godror + Instant Client"]
      PG["postgres · Release 2"]
      HTTP["http · Release 2"]
      LLM["llm · Release 3"]
    end
    OBS["Observabilidad · slog JSON · OTel métricas/trazas"]
  end

  BORDE --> RUTA
  DESP --> CONTRATO --> ORA & PG & HTTP & LLM
  ORA --> OR[(Oracle · procedimientos existentes)]
  CAT[(PostgreSQL · catálogo)] -. polling 60 s .-> SNAP
  DISCO[(Volumen · snapshot.json)] -. arranque degradado A43 .-> SNAP
  SNAP --> RUTA
  GEST --> CONTRATO
```

## Arranque y recarga (§3.2, A20, A23, A43)

```mermaid
sequenceDiagram
  participant M as main
  participant R as Registro (contrato)
  participant CI as Ciclo
  participant DB as Catálogo (PostgreSQL)
  participant D as Disco
  participant G as Gestor de fuentes
  participant K as Conector (una instancia por fuente)

  Note over M,R: init(): cada conector se registra por tipo (A8)
  M->>M: valida entorno y JWK Set (A44)
  M->>CI: Arrancar
  CI->>DB: leer catálogo publicado (REPEATABLE READ)
  alt base disponible y catálogo válido
    DB-->>CI: catálogo
  else base caída o catálogo inválido
    CI->>D: leer snapshot (formato, hash, antigüedad ≤ 24 h)
    D-->>CI: catálogo persistido (origen disco)
  end
  CI->>CI: Construir + validar (A44, R5)
  CI->>G: Construir conjunto
  par una por fuente, en paralelo (A20)
    G->>R: Nuevo(tipo)
    G->>K: Inicializar(descriptor con secretos resueltos)
    K-->>G: nivel BASE / DECLARADO o error → NO_DISPONIBLE
  end
  CI->>CI: reemplazo atómico de la generación
  CI->>D: persistir (atómico, sin secretos)
  loop cada 60 s
    CI->>DB: SELECT version
    opt cambió
      CI->>CI: candidato → validar → inicializar conectores → reemplazo → drenar la generación anterior (A23, A24)
    end
  end
```

## Una petición (§3.1 corregido)

```mermaid
sequenceDiagram
  participant C as Consumidor
  participant B as Borde
  participant N as Núcleo
  participant K as Conector Oracle
  participant O as Oracle

  C->>B: GET /clientes/123 (Bearer)
  B->>B: t0 monótono · X-Request-Id · IP confiable · span gateway
  B->>N: generación vigente (snapshot + conectores ya inicializados)
  N->>N: ruta → 404 plano si no existe
  N->>N: token local (kid→clave, alg fijo) → 401 / grant → 403
  N->>N: cuota por (consumidor, servicio) → 429 + Retry-After
  N->>N: parámetros (A40) → 400 PARAMETRO_INVALIDO antes de tomar conexión
  N->>K: Ejecutar(solicitud estructurada) con plazo y grabador
  K->>K: t_pre_conexion · cola A27 (→ 503 SATURACION) · t_post_conexion
  K->>O: BEGIN op(ARG => :e1, …); END;   [t_pre_runtime … t_post_runtime]
  alt ejecución correcta
    O-->>K: terna (TERNA / JSON_CLOB)
    K-->>N: envelope (cuerpo opaco)
    N->>N: A18: 500→502 · allowlist de cabeceras · 5xx de passthrough sustituido
    N-->>C: código + cabeceras admitidas + cuerpo intacto
  else excepción
    O-->>K: ORA-nnnnn
    K->>K: TraducirError → vocabulario cerrado
    K-->>N: ErrorGateway (causa nativa solo al log)
    N-->>C: {codigo, mensaje, detalles}
  end
  B->>B: peticion_completada · métricas · spans desde las marcas (después de responder)
```
