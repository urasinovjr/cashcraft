# Деплой на сервер

Хватит простой виртуалки на Ubuntu 22.04 с 2 vCPU, 2 ГБ RAM и белым IP.

Заходим по SSH, ставим Docker, плагин Compose, `make` и `git`:

```bash
ssh root@<VM_IP>
sudo apt update && sudo apt -y upgrade
sudo apt -y install docker.io docker-compose-plugin make git
```

Клонируем проект и делаем `.env` из заготовки (внутри обязательно меняем `JWT_SECRET`):

```bash
git clone https://github.com/urasinovjr/cashcraft.git
cd cashcraft
cp .env.example .env
```

Если включен UFW, открываем 8080:

```bash
sudo ufw allow 8080/tcp
```

Поднимаем базу с Redis, ждем `healthy` и накатываем таблицы из `migrations` (если `goose` не ставили, можно прогнать через `psql` прямо в контейнере):

```bash
docker compose up -d db redis
docker compose ps

for f in migrations/*.sql; do
  sed '/-- +goose Down/,$d' "$f" | docker compose exec -T db psql -U postgres -d cashapp
done
```

Запускаем сами сервисы:

```bash
make compose-up
docker compose ps
```

С домашнего компьютера проверяем, что шлюз отвечает снаружи:

```bash
curl http://<VM_IP>:8080/ping
curl http://<VM_IP>:8080/ready
```

На `/docs` откроется Swagger, а сам адрес уже можно вбивать в Google Таблицу.
