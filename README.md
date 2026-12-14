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

## Atualização para v0.3.0

Aplique as migrações até 98 antes de atualizar os consumidores. Faça backup antes da atualização. Os bancos já provisionados conservam as atribuições e revogações de permissões existentes. Revise as concessões de agendas, evidências e contas de serviço para o papel de administrador conforme a política de acesso da instalação. Os novos bancos incluem essas permissões no papel de administrador, sem criar contas.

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

O smoke cria uma stack descartável, aplica as migrations, verifica o provisionamento e executa integração gRPC com MySQL real.
