# Research summary

Актуальный продуктовый scope задаёт только [`capabilities.yaml`](../registry/capabilities.yaml), а evidentiary status — только [`findings.jsonl`](../registry/findings.jsonl). Старые `final.md`, gaps и continuation backlog сохранены в `archive/` исключительно как исторические источники формулировок.

## Первый релиз

`NOW` охватывает auth/RBAC, listeners, certificates, beacon enrollment/check-in, gateway/task lifecycle, команды и результаты, artifact transfer, events, payload build и минимальный operator UI. Acceptance criteria и intentional security corrections хранятся рядом с каждой capability.

`NEXT` содержит automation/live output и recovery/network intelligence. Remote-management и интеграционные extras отложены в `LATER`. License/research-journal/plugin/replay и generic compatibility CRUD находятся в `WONT`.

## Граница совместимости

Точная legacy wire compatibility, неизвестные loader formats, неподтверждённая native semantics и точные legacy build transforms имеют решение `EVIDENCE-BLOCKED`. Собственная реализация payload и gateway разрешена, но не может называться точной legacy-совместимостью.

## Evidence health

Исторические `FND-038…053` восстановлены без переиспользования ID. Там, где сохранился только текст старого отчёта, статус установлен в `evidence-gap` с конкретным требованием к будущему доказательству. Route catalog восстановлен отдельным static experiment для закреплённых Server/ApiClient artifacts; его limitations явно отделяют client contract от неизвестной legacy action-level authorization matrix.

Проверка корпуса: `python3 research/tools/audit.py`.

