-- PLANTILLA. El esquema, la tabla, las columnas y los códigos de servicio del
-- registro de producción no se publican. Acá se nombran de forma genérica:
--   registro_peticiones(servicio, inicio, fin)  -- una fila por petición atendida
--   perfil_servicio(servicio, perfil)           -- clasificación de la línea base
-- Para correrla, reemplazar esos nombres por los del registro real.
--
-- Variante reducida de p95_diario.sql: mismo período, misma latencia (fin − inicio),
-- mismas cubetas y mismo criterio de percentil (límite inferior de la cubeta donde
-- la acumulada alcanza la fracción), pero el percentil se calcula en la base.
-- Devuelve 2 filas por día (GLOBAL y REGISTRO_UNICO, los perfiles de R21):
-- 122 filas para los 61 días. Solo lee.
--
-- Recorre las mismas filas que la completa. Si tarda demasiado, correrla por
-- tramos de días COMPLETOS cambiando las dos fechas marcadas con <<<, y juntar
-- las salidas en un solo archivo (los encabezados repetidos no molestan).
--
-- Salida: DIA, PERFIL, N, P50, P95, P99. La lee el mismo p95_diario.py.
with base as (
    select trunc(p.inicio) as dia
         , case
             when p.servicio in (select servicio from perfil_servicio where perfil = 'REGISTRO_UNICO')
               then 1 else 0
           end as es_registro_unico
         , ( extract(day    from (p.fin - p.inicio)) * 86400
           + extract(hour   from (p.fin - p.inicio)) * 3600
           + extract(minute from (p.fin - p.inicio)) * 60
           + extract(second from (p.fin - p.inicio)) ) * 1000 as duracion_ms
      from registro_peticiones p
     where p.inicio >= timestamp '2026-08-01 00:00:00'  -- <<< desde (incluido)
       and p.inicio <  timestamp '2026-10-01 00:00:00'  -- <<< hasta (excluido)
       and p.fin is not null
)
, histograma as (
    select dia
         , intervalo_ms
         , count(*)               as n_global
         , sum(es_registro_unico) as n_registro
      from (select b.dia
                 , b.es_registro_unico
                 , case
                     when duracion_ms < 10    then floor(duracion_ms * 10) / 10
                     when duracion_ms < 1000  then floor(duracion_ms)
                     when duracion_ms < 10000 then floor(duracion_ms / 10) * 10
                     else floor(duracion_ms / 1000) * 1000
                   end as intervalo_ms
              from base b)
     group by dia, intervalo_ms
)
, por_perfil as (
    select dia, 'GLOBAL' as perfil, intervalo_ms, n_global as cantidad from histograma
    union all
    select dia, 'REGISTRO_UNICO', intervalo_ms, n_registro from histograma where n_registro > 0
)
, acumulado as (
    select dia
         , perfil
         , intervalo_ms
         , sum(cantidad) over (partition by dia, perfil order by intervalo_ms) as acumulada
         , sum(cantidad) over (partition by dia, perfil)                       as total
      from por_perfil
)
select to_char(dia, 'yyyy-mm-dd') as dia
     , perfil
     , max(total)                 as n
     , to_char(min(case when acumulada >= 0.50 * total then intervalo_ms end), 'fm9999999990.0', 'nls_numeric_characters=''.,''') as p50
     , to_char(min(case when acumulada >= 0.95 * total then intervalo_ms end), 'fm9999999990.0', 'nls_numeric_characters=''.,''') as p95
     , to_char(min(case when acumulada >= 0.99 * total then intervalo_ms end), 'fm9999999990.0', 'nls_numeric_characters=''.,''') as p99
  from acumulado
 group by dia, perfil
 order by 1, 2
