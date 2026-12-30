# Security / Безопасность

[English README](README.md) · [Русский README](README-RU.md)

## English

This project ships unsigned native plugin packages. Review the source and use only approved installation methods. Keep TLS certificate verification enabled outside isolated test environments; disabling it does not authenticate the server.

Default access is read-only. Docker lifecycle actions and managed-stack redeploy require separate connection-level opt-ins, explicit confirmation and Portainer authorization. There are no MCP write tools or automatic retries of writes. Removing a stopped container does not remove volumes or force-stop it. A compose YAML backup can contain secrets; protect it. These controls reduce risk but do not guarantee safe production changes or atomic concurrency.

Report suspected vulnerabilities privately to the repository owner, using GitHub private vulnerability reporting if available. Do not submit exploit details, credentials, tokens, production YAML, internal hostnames or customer data in a public issue. For ordinary bugs, use sanitized reproduction data.

## Русский

Проект распространяет неподписанные пакеты с нативным кодом. Проверяйте исходники и используйте только разрешённые способы установки. Не отключайте проверку TLS вне изолированных тестовых окружений: без неё подлинность сервера не проверяется.

По умолчанию доступ только на чтение. Действия с Docker-контейнерами и обновление управляемого стека требуют независимых разрешений подключения, явного подтверждения и прав Portainer. MCP не выполняет запись; автоматических повторов записи нет. Удаление остановленного контейнера не удаляет тома и не останавливает его принудительно. Резервные копии YAML могут содержать секреты. Эти ограничения уменьшают риск, но не гарантируют безошибочное изменение PROD или атомарную конкурентную запись.

О предполагаемых уязвимостях сообщайте владельцу репозитория приватно, через GitHub private vulnerability reporting, если оно доступно. Не публикуйте детали эксплуатации, пароли, токены, рабочие YAML, внутренние адреса и клиентские данные. Для обычных ошибок используйте обезличенные примеры.
