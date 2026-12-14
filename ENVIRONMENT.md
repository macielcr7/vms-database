# Configuração do vms-database

Este documento descreve as variáveis de ambiente consumidas pelo `vms-database`, com base no loader real em `internal/config/config.go` e no bootstrap atual do serviço.

## Docker Compose

O arquivo `.env` fornece as credenciais do MySQL e as duas strings de conexão exigidas por [compose.yaml](compose.yaml). A aplicação recebe `MYSQL_DSN`, e o migrador recebe `MIGRATION_DATABASE_URL`. Use `.env.runtime` para opções adicionais do processo. As portas do contêiner são fixadas pelo Compose, e as portas publicadas em loopback podem ser alteradas pelas variáveis `VMS_DATABASE_GRPC_HOST_PORT`, `VMS_DATABASE_METRICS_HOST_PORT` e `VMS_DATABASE_MYSQL_HOST_PORT`.

## Regras rápidas

- `MYSQL_DSN` é a única variável estritamente obrigatória para o serviço subir.
- `GRPC_PORT` e `METRICS_PORT` não podem ser iguais.
- Canais de alerting são todos opt-in: nada externo é acionado enquanto os flags `*_ENABLED` estiverem `false`.
- Quando `OTEL_ENABLED=true`, o serviço passa a respeitar também as variáveis padrão da SDK Go para OTLP, como `OTEL_EXPORTER_OTLP_ENDPOINT`.

## Core Runtime

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `GRPC_PORT` | Opcional | `50051` | Porta do servidor gRPC interno. |
| `METRICS_PORT` | Opcional | `9101` | Porta HTTP de `healthz`, `readyz` e `metrics`. |
| `LOG_LEVEL` | Opcional | `info` | Nível de log do processo. |
| `OTEL_ENABLED` | Opcional | `false` | Liga tracing via OpenTelemetry. |
| `MYSQL_DSN` | Obrigatória | sem default válido | DSN do MySQL usado pelo serviço. Cada conexão física usa `utf8mb4` e `utf8mb4_unicode_ci`. A checagem inicial tem orçamento de 5 s. O prazo padrão de abertura das conexões é 5 s, ajustável com `timeout` no DSN. |

## Generic Webhook

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `ALERT_WEBHOOK_ENABLED` | Opcional | `false` | Habilita envio assíncrono para um webhook genérico. |
| `ALERT_WEBHOOK_URL` | Condicional | vazio | Endpoint de destino; obrigatório quando `ALERT_WEBHOOK_ENABLED=true`. |
| `ALERT_WEBHOOK_BEARER_TOKEN` | Opcional | vazio | Bearer token enviado no webhook genérico. |
| `ALERT_WEBHOOK_SECRET` | Opcional | vazio | Se definido, assina o payload com HMAC-SHA256 via `X-VMS-Timestamp` e `X-VMS-Signature`. |
| `ALERT_WEBHOOK_TIMEOUT_SECONDS` | Opcional | `5` | Timeout por entrega do webhook. |
| `ALERT_WEBHOOK_QUEUE_SIZE` | Opcional | `100` | Tamanho do buffer interno de eventos pendentes. |
| `ALERT_WEBHOOK_MIN_SEVERITY` | Opcional | `low` | Severidade mínima enviada para o webhook. |
| `ALERT_DYNAMIC_CONFIG_CACHE_SECONDS` | Opcional | `30` | TTL do cache de overlay dinâmico de alerting em `system_config`. |

## Slack

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `ALERT_SLACK_ENABLED` | Opcional | `false` | Habilita notificações de alertas no Slack. |
| `ALERT_SLACK_WEBHOOK_URL` | Condicional | vazio | Incoming Webhook do Slack; obrigatório quando `ALERT_SLACK_ENABLED=true`. |
| `ALERT_SLACK_CHANNEL` | Opcional | vazio | Canal de destino, quando exigido pelo workspace/payload. |
| `ALERT_SLACK_TIMEOUT_SECONDS` | Opcional | `5` | Timeout por chamada ao Slack. |
| `ALERT_SLACK_QUEUE_SIZE` | Opcional | `100` | Buffer interno de mensagens Slack. |
| `ALERT_SLACK_MIN_SEVERITY` | Opcional | `high` | Severidade mínima que gera mensagem no Slack. |
| `ALERT_SLACK_DIGEST_WINDOW_SECONDS` | Opcional | `15` | Janela de agrupamento para digest. |
| `ALERT_SLACK_DIGEST_MAX_ITEMS` | Opcional | `10` | Máximo de alertas por digest. |
| `ALERT_SLACK_NOTIFY_ACKNOWLEDGED` | Opcional | `false` | Envia follow-up quando um alerta é acknowledged. |
| `ALERT_SLACK_NOTIFY_RESOLVED` | Opcional | `false` | Envia follow-up quando um alerta é resolvido. |
| `ALERT_SLACK_RENOTIFY_WINDOW_SECONDS` | Opcional | `900` | Janela mínima antes de nova notificação do mesmo alerta. |
| `ALERT_SLACK_TYPE_MIN_SEVERITIES` | Opcional | vazio | Override por `alert_type` no formato `TYPE=severity,TYPE=severity`. |
| `ALERT_SLACK_MAINTENANCE_WINDOW_UTC` | Opcional | vazio | Janela diária fixa em UTC no formato `HH:MM-HH:MM`. |
| `ALERT_SLACK_MAINTENANCE_SCHEDULE_UTC` | Opcional | vazio | Janela semanal em UTC no formato `mon,wed@22:00-23:00;fri@01:00-02:00`. |
| `ALERT_SLACK_MAINTENANCE_CALENDAR_UTC` | Opcional | vazio | Janelas absolutas em UTC para calendário de manutenção. |
| `ALERT_SLACK_MAINTENANCE_ALERT_TYPES` | Opcional | vazio | Lista de `alert_type` afetados pela manutenção. |
| `ALERT_SLACK_MAINTENANCE_BYPASS_MIN_SEVERITY` | Opcional | `critical` | Severidade mínima que ignora a manutenção. |
| `ALERT_SLACK_ESCALATE_FROM_CHANNEL` | Opcional | vazio | Canal base para política de escalonamento do Slack. |
| `ALERT_SLACK_ESCALATE_AFTER_NOTIFICATIONS` | Opcional | `0` | Quantidade de reenvios antes de escalar. |
| `ALERT_SLACK_ESCALATION_ALERT_TYPES` | Opcional | vazio | Lista de `alert_type` elegíveis para escalonamento. |

## PagerDuty

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `ALERT_PAGERDUTY_ENABLED` | Opcional | `false` | Habilita integração com PagerDuty Events API. |
| `ALERT_PAGERDUTY_EVENTS_API_URL` | Opcional | `https://events.pagerduty.com/v2/enqueue` | Endpoint da Events API v2. |
| `ALERT_PAGERDUTY_API_URL` | Opcional | `https://api.pagerduty.com` | Base URL da REST API do PagerDuty. |
| `ALERT_PAGERDUTY_API_TOKEN` | Condicional | vazio | Token REST; necessário para webhook correlation e notas remotas. |
| `ALERT_PAGERDUTY_FROM_EMAIL` | Condicional | vazio | Email do usuário que assina notas REST; exige `ALERT_PAGERDUTY_API_TOKEN`. |
| `ALERT_PAGERDUTY_WEBHOOK_ENABLED` | Condicional | `false` | Habilita o webhook interno V3 do PagerDuty; exige `ALERT_PAGERDUTY_ENABLED=true`. |
| `ALERT_PAGERDUTY_WEBHOOK_SECRET` | Condicional | vazio | Secret do webhook V3; obrigatório quando `ALERT_PAGERDUTY_WEBHOOK_ENABLED=true`. |
| `ALERT_PAGERDUTY_ROUTING_KEY` | Condicional | vazio | Routing key da Events API; obrigatória quando `ALERT_PAGERDUTY_ENABLED=true`. |
| `ALERT_PAGERDUTY_TIMEOUT_SECONDS` | Opcional | `5` | Timeout por chamada ao PagerDuty. |
| `ALERT_PAGERDUTY_QUEUE_SIZE` | Opcional | `100` | Buffer interno de envio ao PagerDuty. |
| `ALERT_PAGERDUTY_MIN_SEVERITY` | Opcional | `critical` | Severidade mínima que abre incidente remoto. |
| `ALERT_PAGERDUTY_RENOTIFY_WINDOW_SECONDS` | Opcional | `1800` | Janela mínima para re-notify do mesmo alerta. |
| `ALERT_PAGERDUTY_ALERT_URL_BASE` | Opcional | vazio | Base URL usada para compor links do alerta no payload. |
| `ALERT_PAGERDUTY_RUNBOOK_URL` | Opcional | vazio | Link de runbook anexado ao incidente remoto. |

## Email

| Variável | Status | Default | Descrição |
| --- | --- | --- | --- |
| `ALERT_EMAIL_ENABLED` | Opcional | `false` | Habilita notificações por SMTP. |
| `ALERT_EMAIL_SMTP_HOST` | Condicional | vazio | Host SMTP; obrigatório quando `ALERT_EMAIL_ENABLED=true`. |
| `ALERT_EMAIL_SMTP_PORT` | Opcional | `587` | Porta SMTP. |
| `ALERT_EMAIL_SMTP_USERNAME` | Condicional | vazio | Usuário SMTP; obrigatório quando `ALERT_EMAIL_SMTP_PASSWORD` estiver preenchido. |
| `ALERT_EMAIL_SMTP_PASSWORD` | Opcional | vazio | Senha SMTP. |
| `ALERT_EMAIL_FROM` | Condicional | vazio | Remetente; obrigatório quando `ALERT_EMAIL_ENABLED=true`. |
| `ALERT_EMAIL_TO` | Condicional | vazio | Lista de destinatários; obrigatória quando `ALERT_EMAIL_ENABLED=true`. |
| `ALERT_EMAIL_SUBJECT_PREFIX` | Opcional | `[VMS]` | Prefixo usado no assunto do email. |
| `ALERT_EMAIL_SMTP_STARTTLS` | Opcional | `true` | Liga `STARTTLS` no envio SMTP. |
| `ALERT_EMAIL_TIMEOUT_SECONDS` | Opcional | `5` | Timeout por envio SMTP. |
| `ALERT_EMAIL_QUEUE_SIZE` | Opcional | `100` | Buffer interno de emails pendentes. |
| `ALERT_EMAIL_MIN_SEVERITY` | Opcional | `critical` | Severidade mínima enviada por email. |
| `ALERT_EMAIL_DIGEST_WINDOW_SECONDS` | Opcional | `30` | Janela de agrupamento para digest por email. |
| `ALERT_EMAIL_DIGEST_MAX_ITEMS` | Opcional | `10` | Máximo de itens por digest. |
| `ALERT_EMAIL_NOTIFY_ACKNOWLEDGED` | Opcional | `false` | Envia follow-up quando o alerta é acknowledged. |
| `ALERT_EMAIL_NOTIFY_RESOLVED` | Opcional | `false` | Envia follow-up quando o alerta é resolvido. |
| `ALERT_EMAIL_RENOTIFY_WINDOW_SECONDS` | Opcional | `1800` | Janela mínima antes de novo email do mesmo alerta. |
| `ALERT_EMAIL_TYPE_MIN_SEVERITIES` | Opcional | vazio | Override por `alert_type` no formato `TYPE=severity,TYPE=severity`. |
| `ALERT_EMAIL_MAINTENANCE_WINDOW_UTC` | Opcional | vazio | Janela diária fixa em UTC no formato `HH:MM-HH:MM`. |
| `ALERT_EMAIL_MAINTENANCE_SCHEDULE_UTC` | Opcional | vazio | Janelas semanais em UTC para suppressão controlada. |
| `ALERT_EMAIL_MAINTENANCE_CALENDAR_UTC` | Opcional | vazio | Janelas absolutas em UTC para calendário de manutenção. |
| `ALERT_EMAIL_MAINTENANCE_ALERT_TYPES` | Opcional | vazio | Lista de `alert_type` afetados pela manutenção. |
| `ALERT_EMAIL_MAINTENANCE_BYPASS_MIN_SEVERITY` | Opcional | `critical` | Severidade mínima que ignora a manutenção. |
| `ALERT_EMAIL_ESCALATE_FROM_CHANNEL` | Opcional | vazio | Canal base para política de escalonamento do email. |
| `ALERT_EMAIL_ESCALATE_AFTER_NOTIFICATIONS` | Opcional | `0` | Quantidade de reenvios antes de escalar. |
| `ALERT_EMAIL_ESCALATION_ALERT_TYPES` | Opcional | vazio | Lista de `alert_type` elegíveis para escalonamento. |

## Notas operacionais

- Use `services/vms-database/.env` apenas para overrides locais; o arquivo versionado deve continuar sendo `services/vms-database/.env.example`.
- Se você alterar `MYSQL_USER`, `MYSQL_PASSWORD` ou `MYSQL_DATABASE` no `.env` raiz do compose, o `MYSQL_DSN` efetivo do `vms-database` também precisa acompanhar.
- `/readyz` consulta o MySQL com prazo de 750 ms. O health gRPC acompanha a dependência a cada segundo. A instância retira a prontidão antes de drenar o gRPC e compartilha uma janela total de 10 s com os notificadores.
- O retry durável de webhook reserva cada entrega durante 60 s com orçamento de 45 s para a tentativa. Drene os dispatchers antigos antes de iniciar as réplicas da versão nova para preservar a posse durante a troca.
- Produção deve sempre definir explicitamente os endpoints/secrets dos canais realmente habilitados; não dependa de defaults vazios.

## Chaves dos provedores de identidade

Para usar segredos de provedores OIDC, configure as duas variáveis no processo. O Compose aceita um arquivo local `.env.runtime`. Preserve as chaves anteriores durante a rotação até concluir a migração dos segredos.

| Variável | Uso | Padrão | Descrição |
| --- | --- | --- | --- |
| `SSO_CLIENT_SECRET_ACTIVE_KEY_ID` | Condicional | vazio | Identificador da chave usada para gravar segredos de provedores administrados pelo painel. Aceita de 1 a 64 caracteres entre letras ASCII, números, hífen e sublinhado. |
| `SSO_CLIENT_SECRET_KEYS` | Condicional | vazio | Objeto JSON que associa IDs a chaves AES-256 de 32 bytes em Base64 padrão. O serviço usa o ID salvo no banco para escolher a chave de leitura. |
