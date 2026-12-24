-- PLANTILLA. El esquema, la tabla, las columnas y los códigos de servicio del
-- registro de producción no se publican. Acá se nombran de forma genérica:
--   registro_peticiones(servicio, inicio, fin)  -- una fila por petición atendida
--   perfil_servicio(servicio, perfil)           -- clasificación de la línea base
-- Para correrla, reemplazar esos nombres por los del registro real.
--
-- Variabilidad diaria del p95 de api-helios (criterio de aceptación, Entrega 3 §5.e).
--
-- Mismo período, misma latencia (fin − inicio) y mismas cubetas que la línea base
-- de la Entrega 2 (§1.b), agrupadas por día y por perfil. La salida es un
-- histograma, no percentiles: los percentiles se calculan fuera con
-- herramientas/linea_base/p95_diario.py, igual que en la línea base.
--
-- Perfiles: clasificación de la línea base (tablero «Línea base de api-helios»),
-- 26 + 9 + 18 servicios. Los 15 sin clasificar entran solo en GLOBAL.
--
-- Salida esperada: ~61 días × 4 perfiles × ~1.100 cubetas (≤ 300 mil filas).
-- Exportar a CSV con encabezado: DIA, PERFIL, INTERVALO_MS, CANTIDAD.
with base as (
    select trunc(p.inicio) as dia
         , case
             when p.servicio in (select servicio from perfil_servicio where perfil = 'REGISTRO_UNICO')
               then 'REGISTRO_UNICO'
             when p.servicio in (select servicio from perfil_servicio where perfil = 'CONJUNTO')
               then 'CONJUNTO'
             when p.servicio in (select servicio from perfil_servicio where perfil = 'ESCRITURA')
               then 'ESCRITURA'
             else 'SIN_CLASIFICAR'
           end as perfil
         , ( extract(day    from (p.fin - p.inicio)) * 86400
           + extract(hour   from (p.fin - p.inicio)) * 3600
           + extract(minute from (p.fin - p.inicio)) * 60
           + extract(second from (p.fin - p.inicio)) ) * 1000 as duracion_ms
      from registro_peticiones p
     where p.inicio >= timestamp '2026-08-01 00:00:00'
       and p.inicio <  timestamp '2026-10-01 00:00:00'
       and p.fin is not null
)
, con_intervalo as (
    select b.dia
         , b.perfil
         , case
             when duracion_ms < 10    then floor(duracion_ms * 10) / 10
             when duracion_ms < 1000  then floor(duracion_ms)
             when duracion_ms < 10000 then floor(duracion_ms / 10) * 10
             else floor(duracion_ms / 1000) * 1000
           end as intervalo_ms
      from base b
)
select to_char(dia, 'yyyy-mm-dd')                                  as dia
     , case when grouping(perfil) = 1 then 'GLOBAL' else perfil end as perfil
     , intervalo_ms
     , count(*)                                                    as cantidad
  from con_intervalo
 group by grouping sets ( (dia, perfil, intervalo_ms)
                        , (dia, intervalo_ms) )
 order by 1, 2, 3
