# Evidencias de la evaluación

Las evidencias que respaldan el libro (anexo D, «Disponibilidad de las evidencias») están en `docs/release3/`:

- `estres/corridas/<fecha>-<perfil>/`: condiciones de cada corrida, registro completo del gateway, resultados de k6, métricas, recursos y percentiles.
- `seguridad/`: los 62 casos de caja negra, con su petición y su respuesta, y govulncheck.
- `ords/`: caso de prueba con ORDS.

Los archivos de más de 95 MiB están partidos en trozos (`*.parte-aa`, `*.parte-ab`, …), porque GitHub no admite archivos de más de 100 MiB. Después de clonar:

```bash
scripts/evidencias.sh reconstruir   # une las partes y verifica las huellas de SHA256SUMS
```

`SHA256SUMS` tiene la huella de cada archivo tal como se usó. `partidos.txt` lista los que se versionan partidos.

Los datos de producción de api-helios (`docs/release3/instana/` y el tablero de la línea base) no se publican: la autorización de la organización (anexo H del libro) limita su uso al tribunal evaluador y a los docentes responsables. Están en una carpeta de acceso restringido a las cuentas institucionales de la facultad (enlace en la sección 5.8 del libro); el tablero, en una copia saneada. Las huellas de la serie diaria están en `SHA256SUMS`.
