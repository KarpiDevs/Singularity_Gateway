# Fase 9 · Cierre de Release 1

**Estado:** ⚠️ terminada salvo el criterio que exige api-helios real · 2026-09-24

## Qué se hizo

| Alcance del plan | Resultado |
|---|---|
| Suite completa: unitarias del contrato y del núcleo, integración base → snapshot, smoke del conector Oracle | ✅ `make test` (16 paquetes, `-race`) y `make integracion` (PostgreSQL 17 + Oracle Free 23 con testcontainers, `-race`): todo en verde |
| Verificación del corte de A28 | ✅ `despacho_test.TestCorteA28`: propio + runtime + adquisición = total exacto, ningún segmento negativo, el runtime contiene la espera de la fuente y el total no supera la latencia medida fuera del handler (ej.: externa 18,48 ms · total 18,43 ms = 0,17 + 18,26 + 0,00008 ms) |
| Guía para quienes desarrollan servicios | ✅ `docs/guia_servicios.md`: formas de retorno, 500 prohibido, cabeceras admitidas, tipos que llegan, cuerpo validado por el procedimiento, `ORA-20000..20999` redactado para el consumidor, método de prueba idempotente |
| Procedimientos operativos | ✅ `docs/operacion.md`: despliegue, publicación de cambios, deshabilitación de consumidor (con recarga forzada), rotación de claves (con reinicio), fuente caída, arranque degradado y anulación, sondas, corridas de evaluación |
| Diagramas de 2.3.3 rehechos | ✅ `docs/diagramas.md` (Mermaid): capas; arranque y recarga con snapshot en memoria y resolución tipo→implementación al arranque; una petición |
| Tamaño de imagen (contrapartida de A39) | ✅ linux/arm64 **346 MB en disco / 84,5 MB comprimida** con el binario completo (fase 0: 308 / 74,7 MB) |

## Criterio de terminación

> «El gateway sirve un servicio real de api-helios extremo a extremo, con métricas y logs completos, desde la imagen de producción.»

**No verificado: no hay acceso a api-helios.** Lo verificado en su lugar:

- Extremo a extremo **desde la imagen de producción** contra Oracle Free con `FUENTE.PKG_DEMO` (procedimientos existentes, sin objetos instalados por el gateway): fuente `DISPONIBLE` por método declarado; 200/201/400/401/422/502 con los cuerpos esperados; `peticion_completada` con la descomposición completa; `/metricas` con histogramas, estado de fuente, ocupación del pool y versión; `herramientas/percentiles` valida la corrida.
- Lo que falta para cumplir el criterio depende del relevamiento: definición del object type (`OBJETO`), firma del paquete core (`legacy_dispatch`) y acceso a la base con su configuración de conexión real (TLS, wallet).

## Preguntas abiertas acumuladas (Release 1)

| # | Tema | Fase |
|---|---|---|
| 1 | ¿Se confirma la clave de parámetros con índice parcial (tensión §6 ↔ A44)? | 1 |
| 2 | ¿Se confirma la normalización de rutas (literales sin distinguir mayúsculas)? | 1 |
| 3 | `Solicitud.FormaRetorno`: hueco entre A15 y A41 | 2 |
| 4 | Cuerpo del 413: hoy sin cuerpo, para no ampliar el vocabulario cerrado | 4 |
| 5 | Código del sustituto de un 5xx de passthrough (Release 2) | 6 |
| 6 | **A41 / invariante 7:** el enlace por nombre concatena también los nombres de argumento; el texto de la tesis debe ampliarse | 7 |
| 7 | Dónde se declara el «documento con secciones» de A41 | 7 |
| 8 | Desagregar ~1,5 ms de gateway propio con Oracle (lectura de CLOB como `Lob` vs cadena, RS256) | 8 |
