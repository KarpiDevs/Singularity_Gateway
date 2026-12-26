# Avance

Estado corto por fase. Detalle en `docs/faseN.md`. Resoluciones con el autor en `CLAUDE.md` (R1–R14).

| Fase | Estado | Nota |
|---|---|---|
| 0 · Preparación | ✅ | Imagen arm64 308 MB en disco / 74,7 MB comprimida; Instant Client verificado |
| 1 · Esquema y migraciones | ✅ | 30 casos de rechazo por trigger; convertibilidad de defectos pasa a fase 3 |
| 2 · Contrato | ✅ | Solo stdlib (test); `Valor` sellado; hueco A15↔A41: `Solicitud.FormaRetorno` |
| 3 · Snapshot | ✅ | R5 (validador por tipo) y R6 (política informada); 5 criterios del plan con test; integración base→snapshot |
| 4 · Borde HTTP | ✅ | 4 criterios con test + humo real (base y disco); pregunta: cuerpo del 413 |
| 5 · Auth y cuotas | ✅ | Adversos 2.3.5 en unidad y HTTP; solo RS256; cuotas con synctest |
| 6 · Parámetros y envelope | ✅ | 4 criterios con test; pregunta: código del sustituto 5xx de passthrough |
| 7 · Conector Oracle | 7.1 ✅ · 7.2 ⏳ | 5 criterios contra Oracle Free real + e2e; OBJETO y legacy_dispatch esperan el relevamiento |
| 8 · Observabilidad | ✅ | Métricas/trazas/percentiles; trazado al 10 % cuesta +1,9 µs/op; pendiente: desagregar 1,5 ms de gateway propio con Oracle |
| 9 · Cierre Release 1 | ⚠️ | Todo verificado salvo servir un servicio real de api-helios (sin acceso); imagen 346 MB |
| 10 · Release 2 | ✅ | R7–R10; núcleo y contrato intactos (huella sha256); 971 líneas por dos conectores; pregunta: allowlist en passthrough |
| Cierre R2 · diagnóstico (10/10) | 🟡 | `docs/release2/diagnostico.md`: build/vet/test unit e integración en verde, cobertura 85,2 %; lint no ejecutado (red). Faltan e2e automatizado y transversales sobre conectores reales. Borrador `docs/release2/Entrega_2.md`. Paso 2 espera confirmación |
| 11 · Release 3 | ⏳ | Alcance: estrés, seguridad, comparativa, informe (LLM → mejoras). R15–R18 aplicadas; seguridad 62/62; `make test`/`integracion` ✅; govulncheck: 12 de stdlib 1.26.8. Comparativa: laboratorio vs. línea base de producción (api-helios no se replica localmente). **04/12:** tanda del libro (incremental 1,5 y 2 CPU, sostenida, picos, ruptura, saturación) válida; con 1,5 CPU (una réplica de api-helios) 1300 rps sin rechazos; codo por pool, no por CPU. **19/12:** libro con formato de la plantilla FP-UNA; cobertura 85,5 %; referencias verificadas; caso ORDS bajo carga (capacidad no concluyente: ORDS no sostuvo 100 rps ni con 4 CPU). **21/12:** R21 **cumple** en global y registro único (margen 8,52 ms) con la serie diaria de Instana, porque el registro por petición de producción ya no estaba disponible; libro sin marcas pendientes; 7 figuras, 40 tablas numeradas e índices de figuras y tablas. Ver `docs/fase11.md` **26/12:** revisión previa a la impresión: evidencias versionadas en el repositorio (etiqueta `v1.0-libro`, archivos grandes partidos, manifiesto SHA-256; datos de producción fuera por el anexo H), condiciones de carga del criterio (control: registro único 1,61 ms a 1000 rps con 1,5 CPU) e interpretación de la hipótesis en 1.4 (ver `fase11.md`). |
| ABM · administración visual | ✅ v1 | Fuentes, servicios y parámetros; binario aparte; ver `docs/abm.md` |
