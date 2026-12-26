# Matriz de verificación de seguridad (2.3.5)

Relaciona cada punto de 2.3.5 del anteproyecto con la evidencia que lo sostiene: tests automatizados (unidad e integración, `make test` / `make integracion`) y casos de caja negra contra la imagen (`herramientas/seguridad/verificar.sh`).

Corrida de referencia: `docs/release3/seguridad/20261030-234129/` — **62/62 casos cumplen**. `make test` y `make integracion` en verde el 30/10/2026 (tras D1–D4).

| Punto de 2.3.5 | Decisiones | Tests automatizados | Caja negra | Estado |
|---|---|---|---|---|
| **Autenticación**: sin credencial, token mal formado, firma ajena, `alg: none`, HS256 con la clave pública, `kid` desconocido, vencido, audiencia ajena, sin `exp` | A10, A12, A25, A37 | `nucleo/auth`: TestAutenticarAdversos, TestCargarJWKSRechazos, TestToleranciaReloj · `nucleo/despacho`: TestAdversosHTTP | AU1.1–6, AU2.* (8 casos) | ✓ |
| **Autorización**: consumidor sin grants, grant sobre otro servicio, dato de identidad obligatorio ausente | A11, A35 | `nucleo/auth`: TestAutorizar · `nucleo/despacho`: TestSinGrantHTTP, TestTokenSubObligatorio | AU3.1–6, AU4, AU5 (control) | ✓ |
| **Inyección**: valores enlazados, nunca concatenados (Oracle, PostgreSQL, cabecera, cuerpo) | A41, inv. 7 | `conector/oracle`: TestConstruirSinConcatenarValores, TestEnlaces · `conector/postgres`: TestSentenciaSinConcatenarValores · integración: TestTernaEnlacePorNombre, TestJSONClobYCuerpo | IN1–IN8, IN12 (control posterior) | ✓ |
| **Validación de parámetros**: tipo, obligatoriedad, cuerpo bien formado sin deserializar, consulta mal formada | A40, inv. 8, **D4** | `nucleo/parametros`: TestConvertirInvalidos · `nucleo/despacho`: TestParametroInvalidoDetalles, TestCuerpoMalFormadoAntesDeConexion, TestConsultaMalFormada | IN9, IN10, IN13 | ✓ (IN13 pasa desde D4) |
| **Recorrido de rutas** por el passthrough y barra codificada | Bloque A, A14 | `nucleo/ruta`: TestBarraCodificadaNoFabricaSegmentos · `borde`: TestBarraCodificadaHTTP | IN11 | ✓ |
| **Credenciales**: referencias en la base, snapshot en disco sin valores, log sin valores, endpoints de diagnóstico | A22, A43, inv. 5 | `nucleo/snapshot`: TestArchivoSinSecretosResueltos, TestResolverSecretos · `nucleo/fuentes`: TestInicializacionYEstados · `abm`: TestSecretoLiteralNoSeMuestraNiSePierde, TestSecretos | CR1, CR2, CR3/*, AI1 | ✓ |
| **Aislamiento entre conectores**: una fuente no accede a recursos asignados a otro (configuración del proceso) | A22, **D3** | `nucleo/snapshot`: TestResolverSecretosFueraDeEspacio · `nucleo/fuentes`: TestInicializacionYEstados (fuente 6) · `abm`: TestValidacionesDelFormulario | CR7 | ✓ parcial: los secretos de una fuente siguen al alcance de otra (limitación documentada de D3) |
| **Superficie administrativa**: no expuesta en el listener público, operaciones mutantes con credencial propia | A42 §3 | `borde`: TestAdminNoExpuestoEnPublico, TestAdmin | CR4/*, CR5, CR6 | ✓ |
| **Exposición de información en errores**: mensaje nativo solo en `slog`; rango reservado de la aplicación; 500 de la fuente; 5xx de passthrough | A5, A16, A18, A26, R7, inv. 4 | `contrato`: TestErroresVocabularioYEstados · `nucleo/despacho`: TestErrorRuntimeSinDetalleNativo, TestFuente500, TestPassthrough5xxSustituido · `conector/oracle`: TestTraducirCodigo · integración: TestTraduccionConOracle, TestTraduccion (PG) | ER1–ER6 | ✓ (el rango reservado se verifica por revisión de los mensajes, ver A26) |
| **Cabeceras de la fuente** (allowlist) | A13 | `nucleo/despacho`: TestAllowlistCabeceras · `conector/oracle`: TestCabeceras | ER7 | ✓ |
| **Control de tráfico y abuso**: cuota por consumidor sin afectar a otros, Retry-After, XFF no confiable | A34, A35, A42 §1–2 | `nucleo/cuotas`: TestVentanaDeslizanteAproximada, TestParesIndependientes, TestRetryAfterRespetado, TestConcurrencia · `borde`: TestResolverOrigen, TestXFFNoConfiableHTTP | TR1–TR4 | ✓ |
| **Agotamiento de recursos**: cuerpos grandes, cuerpos concurrentes, saturación de una fuente | A27, A42 §4, **D1** | `borde`: TestCuerpoExcedidoSinLeer, TestPresupuestoCuerposEnVuelo, TestLimitesDelServidor · `conector/*`: TestSaturacion* | Estrés: perfiles `memoria`, `saturacion` | ✓ (ver corridas de memoria posteriores a D1) |
| **Vulnerabilidades de dependencias** | §1.4 (`govulncheck`) | — | `govulncheck/govulncheck.txt` | ⚠️ 12 alcanzables, todas de la biblioteca estándar de Go 1.26.8 y de `golang.org/x/net` v0.58.0; ninguna en código propio. **Se deja así en Release 3 (R20)**; remediación futura: Go ≥ 1.26.10 y `x/net` ≥ v0.60.0 |
| **Transporte / TLS** | A42 | — | — | ⏳ No verificable en este laboratorio (sin TLS de extremo a extremo); se registra como limitación |

## govulncheck (30/10/2026, v1.1.4)

- Salida: `govulncheck/govulncheck.txt` (alcanzables) y `govulncheck/govulncheck_verbose.txt` (también las importadas no alcanzadas).
- Alcanzables (12): `crypto/x509` (GO-2026-6809, corregido en 1.26.10); `net/http` y `golang.org/x/net` HTTP/2 (GO-2026-6617, 6612, 6611, 6610, 6603); `net/http` CONNECT (GO-2026-6613, 6605); `net/textproto` (GO-2026-6608); `crypto/tls` ECH (GO-2026-6607); `html/template` (GO-2026-6600, 6599 — solo el binario `abm`). Todas corregidas en 1.26.9 salvo la de x509.
- Contexto: el listener público sirve HTTP/1.1 sin TLS (A42), así que las de servidor HTTP/2 no se alcanzan por la red en el despliegue actual aunque el código esté en el grafo de llamadas.
- **No se actualizó el toolchain** (R20, decisión del autor del 31/10): se registra como limitación de Release 3.
