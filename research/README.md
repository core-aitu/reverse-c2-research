# SpecterInsight research corpus

Этот каталог — проверяемый корпус доказательств и спецификаций для собственной C2-реализации по мотивам SpecterInsight. Он не является обещанием побайтовой совместимости.

Единственный путь от продуктового решения к доказательству:

1. Найти capability и её решение `now | next | later | wont | evidence-blocked` в [`registry/capabilities.yaml`](registry/capabilities.yaml).
2. Открыть перечисленные `FND-*` в [`registry/findings.jsonl`](registry/findings.jsonl).
3. Перейти к `OBS-*` в [`registry/observations.jsonl`](registry/observations.jsonl).
4. Проверить `ART-*` по [`evidence/manifest.jsonl.gz`](evidence/manifest.jsonl.gz) и указанный record в `evidence/`, `generated/` или `experiments/`.

`verified` означает только то, что формулировка поддержана указанной цепочкой в зафиксированном scope. `evidence-gap` сохраняет исторический ID и формулировку, но запрещает использовать старый prose как доказательство.

## Навигация

| Раздел | Назначение |
|---|---|
| [`registry/`](registry) | Findings, observations, capability roadmap, gaps и schemas |
| [`evidence/`](evidence) | Immutable snapshot/identity manifests |
| [`specs/`](specs) | Человекочитаемые management, gateway, payload, storage, services и UI contracts |
| [`experiments/`](experiments) | Код, результаты и обязательный `manifest.yaml` каждого опыта |
| [`generated/`](generated) | Машинные managed metadata, IL и индексы |
| [`reports/research-summary.md`](reports/research-summary.md) | Краткая актуальная сводка, построенная на registry |
| [`reports/reproducibility.md`](reports/reproducibility.md) | Условия воспроизведения |
| [`archive/`](archive) | Устаревшие планы и отчёты; не source of truth |

Текущий Operations scope: [`registry/operations.yaml`](registry/operations.yaml) · [границы MVP](specs/product/operations-scope.md) · [extension contract](specs/product/extensibility.md).

## Проверка

```bash
python3 -m pip install -r research/tools/requirements.txt
python3 research/tools/audit.py
```

Команда не запускает оригинальные бинарники. Она проверяет schemas и уникальность ID, цепочки `FND → OBS → ART`, records и hashes, capability roadmap, experiment manifests, Markdown-ссылки, отсутствие tracked build-мусора и полный учёт исходного дерева в migration manifest.

Scope первого релиза — только capability со значением `now`. Для payload/gateway допускается собственная функциональная реализация; точная legacy compatibility остаётся `evidence-blocked`. Известные небезопасные legacy-семантики намеренно исправляются.
