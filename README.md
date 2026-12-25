# Visto · Prospección comercial

MVP de uso interno para descubrir marcas, revisar su encaje comercial y aprobar un primer contacto. La campaña inicial es Visto México. La base arranca sin empresas, personas ni mensajes de ejemplo.

## Arquitectura

Next.js y TypeScript sirven un panel en español. El navegador llama a la API por el mismo origen. Go concentra las reglas de negocio y ejecuta un único worker lógico. PostgreSQL guarda la cola, los resultados, las fuentes y las decisiones. La clave de OpenAI se usa exclusivamente en el servidor.

| Entidad | Responsabilidad |
| --- | --- |
| businesses | Organización propietaria de las campañas |
| campaigns | Mercado, ICP, señales, propuesta y criterios ponderados |
| companies | Identidad compartida por dominio, normalizado a minúsculas y sin www |
| leads | Relación campaña–empresa con puntaje, ajuste al ICP y ejecución más reciente |
| contacts | Nombre, cargo, correo profesional opcional, pasaje citado y URL |
| evidence | Hallazgo, criterio y enlace para la revisión humana |
| outreach | Borrador por lead, evidencia utilizada, estado y fecha de seguimiento |
| runs, tasks | Estado de búsqueda, intentos y checkpoint por empresa |
| run_events | Desglose paso a paso de cada ejecución, visible en Agent Runs |

## Ejecución del agente

1. Crear una campaña con criterios que sumen 100 puntos. Ejecutar una búsqueda desde Campaigns.
2. Go persiste la ejecución y exige una búsqueda web en Responses API. Solicita hasta cinco dominios por ejecución y comunica los ya investigados.
3. Verifica el sitio de cada marca al investigarla. Si la dirección propuesta no aparece, busca el sitio oficial y la corrige; si tampoco, no la guarda. Guarda dominios únicos y sus tareas de investigación en una transacción.
4. Investiga cada empresa por separado. Los criterios sin evidencia aceptada aportan cero. El ajuste al ICP requiere evidencia del mercado y del perfil. El score suma cada peso como máximo una vez y no supera 50 si el ICP queda sin confirmar. Una empresa que falla tres veces se omite sin detener las demás. Después, una segunda consulta busca validación social fuera del sitio (por defecto 10.000 seguidores, 50 reseñas, prensa o creadoras) y evalúa el estilo de marca si la campaña lo define. Sin ambos, el score tampoco supera 50 ni se prepara un mensaje.
5. Guarda la evaluación, los hallazgos, los contactos documentados y el checkpoint juntos. Los correos deben figurar en el pasaje devuelto y pertenecer al dominio de la empresa. El modelo interpreta los sitios y la persona revisora puede consultar los originales. El filtro de URLs verifica procedencia, no la veracidad de cada afirmación.
6. Si confirma el ICP, prepara un mensaje pendiente con un hallazgo y la propuesta de campaña. Desde Outreach se puede editar, aprobar, rechazar y fijar seguimiento. No existe un transporte de envío.
7. Agent Runs muestra progreso y fallos. La cola reintenta cada etapa hasta tres veces. El advisory lock se libera al desconectarse el worker. Una ejecución interrumpida continúa a partir de sus tareas pendientes. El historial de evidencia se conserva cuando se vuelve a evaluar una empresa.

En Companies se pueden agregar hasta cinco empresas a mano (nombre y sitio). Aparecen de inmediato y se investigan como las demás.

Cada criterio queda en Sí, No o Sin datos: solo Sí suma al encaje, y el porcentaje de evidencia indica cuánto del peso tiene respuesta. El ICP se confirma con evidencia directa o deduciéndolo de los hallazgos verificados en el sitio de la marca; el detalle muestra en qué se basó. Las empresas y campañas se pueden eliminar; una empresa eliminada no vuelve a proponerse en esa campaña.

En Marcas cada tarjeta muestra qué falta para contactar y permite aprobar o descartar con un motivo; la búsqueda siguiente usa esas decisiones y las marcas de referencia de la campaña. El worker, cuando está libre, lee la portada de cada marca para guardar hasta tres imágenes, su Instagram y un correo publicado; no usa OpenAI y solo accede a direcciones públicas por HTTPS.

## Arranque local

Requiere Go 1.24+, Node.js 22.12+ con npm y PostgreSQL. Para usar el PostgreSQL del compose, desde este directorio ejecutar:

```sh
export POSTGRES_PASSWORD='cambiar-por-una-clave-local'
docker compose up -d db
export DATABASE_URL="postgres://visto:${POSTGRES_PASSWORD}@127.0.0.1:5432/visto?sslmode=disable"
```

Si ya existe una base, configurar DATABASE_URL para esa instancia. Las tablas y la campaña inicial se crean al iniciar la API. Proporcionar OPENAI_API_KEY mediante el gestor de secretos del entorno. OPENAI_MODEL es opcional y por defecto vale gpt-6-luna. La cuenta necesita acceso a Responses API con web_search y salidas estructuradas.

```sh
cd api
go run .
```

En otra terminal, desde la raíz del proyecto:

```sh
cd web
npm ci
npm run dev -- --hostname 127.0.0.1
```

Abrir http://localhost:3000. La API escucha en 127.0.0.1:8090. LISTEN_ADDR y API_ORIGIN permiten cambiar el enlace. La consola está pensada para acceso local o detrás de un control de acceso privado. La primera versión usa un workspace compartido, sin cuentas ni roles.

## Verificación

```sh
cd web && npm run build
```

Desde api, ejecutar el test de integración contra una base de prueba. Crea un esquema aislado y lo elimina al finalizar. Prueba HTTP con respuestas de OpenAI controladas y persistencia real en PostgreSQL.

```sh
TEST_DATABASE_URL="$DATABASE_URL" go test -v ./...
```

Para verificar el proveedor real, seleccionar Visto México, ejecutar la búsqueda y esperar el estado Completada. Abrir una empresa para contrastar sus fuentes. Una búsqueda puede finalizar con cero coincidencias.

## Presupuesto de OpenAI

Cada ejecución nueva toma su límite de OPENAI_RUN_BUDGET_CENTS (centavos de USD, 130 por defecto). Antes de cada solicitud, incluidos los reintentos, el worker reserva saldo en PostgreSQL mediante una actualización atómica. La reserva se conserva incluso ante un reinicio o una respuesta incierta. Agent Runs muestra el saldo reservado y el tope. El importe facturado puede ser menor.

Se limita cada solicitud a una llamada web, 6000 tokens de salida y tarifa estándar. Con gpt-6-luna se reservan USD 0,06 por solicitud. Con gpt-4o-mini se reservan USD 0,06 por solicitud, considerando dos ventanas de 128k tokens a USD 0,15 por millón, el bloque web de 8000 tokens, la llamada web y la salida. Con gpt-4.1 se reservan USD 4,30 por solicitud para su ventana mayor. Los modelos sin tarifa registrada quedan bloqueados. Se deben revisar estas reservas si cambia la tarifa de OpenAI. Los runs anteriores a esta migración carecen de historial de gasto y se detienen antes de otra llamada facturable.

Para Supabase, el backend utiliza DATABASE_URL desde el servidor. Elegir conexión directa o session pooler (5432) con TLS. El worker usa locks de sesión, por lo que requiere una conexión que conserve la sesión de PostgreSQL.

## Despliegue del prototipo en Vercel

El proyecto usa la raíz del repositorio. Vercel Services enruta /api/ al servidor Go y el resto del tráfico al panel Next.js. Un daemon en Production ejecuta el worker y conserva los checkpoints en Supabase. El daemon consume la cuota de memoria incluso mientras espera trabajo.

El panel y la API comparten la protección de acceso de Vercel. Mantener Vercel Authentication habilitada para todos los deployments, incluidos los dominios de producción, antes de publicar. Las variables de servidor son DATABASE_URL y OPENAI_API_KEY (también se admite VISTO_PROSPECTS_OPEN_API_KEY). La base debe tener el esquema instalado y el rol dedicado debe tener visto_prospects como search_path.
