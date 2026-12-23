# Мастерская

Локальный REST API для одной мастерской. Go 1.26.5, PostgreSQL 18. Все цены целые в копейках, количество в штуках. Откройте каталог с go.mod в GoLand.

## Постоянная база и Swagger UI

[Руководство по серверу, БД, API и Swagger](GUIDE.md)

После распаковки ZIP в новую папку сначала выполните в корне проекта команду `powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\local.ps1 install`. В уже установленном проекте с каталогом .local пропустите установку. Для запуска из корня проекта в PowerShell используйте

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\local.ps1 run
```

[Swagger UI](http://127.0.0.1:8080/swagger/) работает локально. Файлы swagger-ui-dist 5.36.0 встроены в сервер вместе с [описанием API](http://127.0.0.1:8080/swagger/openapi.json). Для первой регистрации откройте POST /register → Try it out, замените почту и пароль и нажмите Execute. Выполните POST /login с теми же данными. Скопируйте значение token без кавычек в Authorize. Все операции выполняются на постоянной базе.

Скрипт local.ps1 принимает команды вместо run. Нужны PostgreSQL 18 в PATH и Go. Кластер запускается по запросу, автозапуска Windows нет.

| Команда | Действие |
|---|---|
| install | Только для новой копии без .local. Создать кластер, роли, базу и применить миграции |
| start | Запустить только PostgreSQL |
| migrate | Применить ожидающие миграции |
| run | Запустить PostgreSQL и Go API |
| stop | Остановить PostgreSQL после завершения API |

В GoLand для подключения к PostgreSQL используйте 127.0.0.1, порт 55432, базу workshop, пользователя workshop_api и пароль из .local/api. Административный пароль хранится в .local/admin. Оба файла текстовые, берегите доступ к каталогу .local. В нём также находится каталог данных .local/data. Он исключён из Git, сохраняйте резервные копии отдельно. Удаление .local приведёт к потере данных.

Версии применяются в транзакции под блокировкой и записываются в schema_migrations. Новые изменения добавляйте отдельным SQL-файлом в migrations и новым блоком в migrate.sql до COMMIT. Миграции направлены вперёд. Для исправления уже применённой версии создайте следующую.

## Альтернативная установка в существующий кластер на 5432

Нужны работающий локальный PostgreSQL и psql в PATH. Скрипт выполняется один раз администратором на сервере, где ещё нет БД workshop и ролей workshop_owner и workshop_api. Сохраните сгенерированный пароль в менеджере паролей для последующих запусков.

```powershell
$env:WORKSHOP_PASSWORD = [guid]::NewGuid().ToString("N")
psql -h 127.0.0.1 -U postgres -d postgres -f setup.sql
$env:DATABASE_URL = "postgres://workshop_api:$($env:WORKSHOP_PASSWORD)@127.0.0.1:5432/workshop?sslmode=disable"
go run .
```

В GoLand задайте DATABASE_URL в Run Configuration для пакета repair. Сервер слушает только 127.0.0.1:8080. Зарегистрируйте владельца до предоставления доступа. Для внешнего доступа понадобятся HTTPS и ограничение частоты запросов на вход.

## Пример во втором терминале

```powershell
$base = 'http://127.0.0.1:8080'
$login = @{email='owner@example.org'; password=([guid]::NewGuid().ToString())} | ConvertTo-Json
# Сохраните пароль из $login
Invoke-RestMethod "$base/register" -Method Post -ContentType application/json -Body $login
$auth = Invoke-RestMethod "$base/login" -Method Post -ContentType application/json -Body $login
$headers = @{Authorization="Bearer $($auth.token)"}
Invoke-RestMethod "$base/products" -Headers $headers
```

## API

POST принимает JSON. Создание возвращает число ID. Все запросы кроме регистрации и входа требуют Authorization с Bearer-токеном на 24 часа. Списки доступны через GET /staff, /clients, /products, /orders, /sales, /movements. GET /orders/{id} и /sales/{id} показывают состав документа. Подставляйте реальные ID.

| POST | Пример JSON |
|---|---|
| /register, /login, /staff | {"email":"tech@example.org","password":"random-password"} |
| /logout | {} |
| /clients | {"name":"Иван","phone":"+375291234567"} |
| /products | {"sku":"LCD1","name":"Экран","price":1500} |
| /receipts | {"product":1,"quantity":5,"cost":800} |
| /orders | {"client":1,"device":"Телефон","problem":"Разбит экран","assignee":1} |
| /orders/1/assign | {"assignee":1} |
| /orders/1/jobs | {"name":"Замена","price":500} |
| /orders/1/parts, /sales | {"items":[{"product":1,"quantity":2}]} |
| /orders/1/status | {"status":"repair"} |

Владелец добавляет сотрудников через /staff и видит отчёты. Сотрудники имеют одинаковый доступ к операциям. Для продажи можно передать client. Статусы new → repair → ready → issued. Из ready можно вернуться в repair. Отмена cancelled до выдачи восстанавливает остаток всех деталей. Списание происходит при добавлении в заказ. Закрытые документы неизменяемы.

GET /reports?from=2026-01-01T00:00:00Z&to=2027-01-01T00:00:00Z возвращает выручку по выданным заказам и продажам за полуоткрытый интервал, текущие остатки и количество заказов по статусам. Выдача и продажа считаются полной оплатой. Нет частичных платежей, кассовых смен и возвратов после продажи.

## Модель данных и проверка

В 3НФ сотрудники и сессии, клиенты, товары, документы, работы и движения разделены. Каждая строка описывает один объект или операцию, связи заданы внешними ключами. Цена в движении фиксирует цену единицы на момент операции. Остатки и суммы вычисляют представления inventory и totals. У workshop_owner нет входа, workshop_api не владеет таблицами.

Для интеграционного теста выполните setup.sql в отдельном чистом кластере и задайте EMPTY_TEST_DATABASE_URL для этой тестовой базы. Запустите go test -count=1 -v . Тест добавляет данные и требует свежей базы при каждом запуске. Без переменной он пропускается.


