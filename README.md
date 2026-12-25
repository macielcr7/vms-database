# vms-database

Serviço gRPC em Go para persistência do VMS sobre MySQL. Centraliza catálogo de DVRs e câmeras, identidade e permissões, sessões, gravações, replays, leases e idempotência. Os clientes e contratos gRPC vêm de [vms-proto-go](https://github.com/macielcr7/vms-proto-go).

## Execução local

Requer Docker com Compose. Para executar Go diretamente, use Go 1.25 ou superior.

1. Copie o [arquivo de exemplo](.env.example) para `.env`.
2. Defina `MYSQL_PASSWORD` e `MYSQL_ROOT_PASSWORD`. Preencha `MYSQL_DSN` e `MIGRATION_DATABASE_URL` com o usuário, a senha da aplicação e o mesmo schema. Use `parseTime=true` no DSN do serviço.
3. Inicie MySQL, aplique as migrations e suba o servidor.

```sh
docker compose up --build -d
curl --fail http://127.0.0.1:9101/readyz
```

As portas publicadas ficam em loopback. O gRPC usa `50051`, e o HTTP de observabilidade usa `9101` com `/healthz`, `/readyz` e `/metrics`. Consulte [as variáveis de ambiente](ENVIRONMENT.md) para configurar a execução.

## Atualização para v0.4.0

Esta versão usa [vms-proto-go v0.4.0](https://github.com/macielcr7/vms-proto-go/tree/v0.4.0). Faça backup, aplique as migrações até 100, atualize o servidor e só então atualize os consumidores. A migração 99 cria as tabelas de recepção de vídeo e a 100 cria índices por DVR nas três tabelas de evidências. Se precisar voltar à aplicação anterior, preserve as tabelas de recepção. Reverter a migração 99 apaga o histórico coletado.

Os bancos já provisionados conservam as atribuições e revogações de permissões existentes. Os novos bancos incluem permissões de agendas, evidências e contas de serviço no papel de administrador, sem criar contas.

### Recepção WebRTC

`ReportVideoReception` aceita lotes de até 64 medições enviadas pelo Gateway. O serviço valida o dono, o condomínio, a validade da sessão e o perfil da câmera. Repetir uma janela já aceita não altera as contagens. `ListVideoReception` retorna totais por hora UTC e perfil nos últimos 1, 7 ou 30 dias. A limpeza periódica remove os dados de recepção com mais de 30 dias em lotes limitados.

Duas janelas consecutivas com perda de pelo menos 2% na mesma sessão e perfil abrem um alerta `WEBRTC_PACKET_LOSS` por câmera. Três janelas com perda de até 0,5% permitem resolvê-lo se nenhum outro player ativo apresentar degradação recente. O alerta pode reabrir após uma pausa. A medição descreve a recepção no navegador e não determina a causa da perda.

### Vínculo do DVR

Em `UpdateDvr`, omitir `condominium_id` preserva o vínculo. Informe um ID positivo para associar o DVR a um condomínio ativo ou envie apenas `clear_condominium=true` para desvincular. A transação exige um administrador global autenticado pelo Gateway com a permissão `dvrs.write` e pelo menos uma de `access_control.read`, `access_control.write` ou `access_control.delete`.

Câmeras pré-configuradas sem histórico podem acompanhar a mudança. Sessões, transmissão contínua, posse ativa, agendas, mídia, evidências e outros dados operacionais impedem a transferência. Nesses casos o serviço retorna `FailedPrecondition` com `dvr_condominium_in_use` sem alterar o cadastro. A edição de uma câmera também impede movê-la entre condomínios.

## Provisionamento de contas

Após aplicar as migrations, crie o administrador explicitamente. O comando lê a senha temporária pela entrada padrão e exige troca no primeiro acesso.

```bash
read -rsp 'Senha temporária do administrador ' admin_password
printf '\n'
printf '%s\n' "$admin_password" |
  docker compose run --rm --no-deps -T vms-database create-user \
    --email seu-email@example.test --name 'Administrador' --role admin
unset admin_password
```

Repetir o comando para a mesma conta ativa e a mesma função preserva a senha existente. Use `--username` para informar um login diferente do e-mail, inclusive quando o e-mail exceder os 50 caracteres do campo de login.

A instalação limpa inclui as funções e permissões padrão e começa com a tabela de usuários vazia. A versão `000018` continua na sequência para bancos existentes. Usuários e credenciais já gravados são preservados durante a atualização. Revise as contas de demonstração de instalações antigas antes de reutilizar o banco em outro ambiente.

## Validação

```sh
go test ./...
go test -race ./...
go vet ./...
bash scripts/smoke-mysql.sh
```

O smoke cria um ambiente descartável, aplica as migrações, verifica o provisionamento e executa a integração gRPC com MySQL real. A suíte inclui a transferência de DVRs, o isolamento dos históricos, o reenvio de lotes e a reincidência de alertas de recepção.
