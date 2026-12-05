# Research summary

Актуальный продуктовый scope задаёт только [`capabilities.yaml`](../registry/capabilities.yaml), а evidentiary status — только [`findings.jsonl`](../registry/findings.jsonl). Старые `final.md`, gaps и continuation backlog сохранены в `archive/` исключительно как исторические источники формулировок.

## Первый релиз

В базовом UI есть ровно три Operations-модуля: **Listeners**, **Implants** и **Sessions**. Auth/RBAC, listener TLS material и audit events остаются платформенными зависимостями, но не создают отдельные Operations-разделы.

Implants ограничены персонализацией одного закреплённого Windows EXE. Generic payload pipeline, произвольные transforms, DLL, shellcode и loaders исключены из базового продукта. Tasks/commands, file transfer, automation и remote extras могут вернуться только как отдельные versioned extensions.

Machine-readable scope находится в [`operations.yaml`](../registry/operations.yaml). Extension contract запрещает feature-ID switches, generic compatibility CRUD и скрытую auto-registration; backend/UI подключают модули через проверяемые descriptors.

## Граница совместимости

Точная legacy wire compatibility, неизвестные loader formats, неподтверждённая native semantics и точные legacy build transforms имеют решение `EVIDENCE-BLOCKED`. Собственная реализация payload и gateway разрешена, но не может называться точной legacy-совместимостью.

## Evidence health

Исторические `FND-038…053` восстановлены без переиспользования ID. Там, где сохранился только текст старого отчёта, статус установлен в `evidence-gap` с конкретным требованием к будущему доказательству. Route catalog восстановлен отдельным static experiment для закреплённых Server/ApiClient artifacts; его limitations явно отделяют client contract от неизвестной legacy action-level authorization matrix.

Проверка корпуса: `python3 research/tools/audit.py`.

