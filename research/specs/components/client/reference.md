# Client и ApiClient

В Main клиент создаёт Avalonia-приложение и передаёт управление StartWithClassicDesktopLifetime. В BuildAvaloniaApp присутствуют вызовы Configure, UsePlatformDetect и UseReactiveUI. Desktop entry связывает этот путь с поставляемой UI.dll. FND-004, FND-014.

В сборке две модели с коротким именем DocumentationViewModel. Одна принадлежит пространству ViewModels, вторая — ViewModels.Controls. Полное имя существенно для воспроизведения исследования. В асинхронных телах обеих найдены вызовы DocumentationAsync и передача работы через диспетчер UI. В варианте Controls дополнительно видны изменения IsLoading. Конструктор этой модели подписывается на таймер и изменение свойства. FND-006.

В изолированном опыте ApiClient разобрал объекты Name, Contents, Children. Корни из его ответа переданы в штатную коллекцию RootEntries модели Controls.DocumentationViewModel. Её метод FindEntryByPath нашёл содержимое существующей страницы и вернул null для отсутствующей. Окно, визуальное дерево и отрисовка Markdown в опыт не входили. FND-008, FND-009.

[Две модели и сигнатуры](../../../generated/managed/named-signatures.jsonl) · [Результат прогона](../../../experiments/documentation/run-1.jsonl) · [Схема взаимодействия](../../ui/documentation.md)

## Расширенная проверка

Серверная запись аудита из PostgreSQL прочитана моделью ApiClient. Штатный фильтр UI проверен на совпадениях текста, типа и времени. Исход Failure воспроизводимо получил цвет #e05c5c. Открытие окна и доставка события по сети в стенд не входили. [Путь события](../../services/audit-event.md) · [Клиентские проверки](../../../experiments/presentation-and-data/run-1.jsonl)

## Следующий этап

Оба штатных контрола открыты в Xvfb; проверена видимость и сохранение прежних данных при 503. [Результаты и свидетельства](../../../archive/legacy-plans/continuation/results.md)
# Дополнение о локальной семантике документации

18 ноября оформлены три завершённые карточки обработчиков DocumentationViewer и обёртки UpdateDocumentation. Автомат обновления получил частичную карточку с двумя EH-областями. Обёртка отбрасывает Task.Run, автомат отбрасывает результат Dispatcher.InvokeAsync, а override отсоединения только вызывает базовый метод. Эти выводы ограничены указанными телами и не устанавливают глобальную политику отмены. [Карточки и координаты IL](../../../generated/managed/semantic-cards/documentation-ui.json) · [Разбор и ограничения](../../../reports/topics/documentation-ui-semantics.md)

Позднейший разбор довёл путь до присваивания Documents. Два опыта показали, что более ранний запрос, завершившийся последним, заменяет видимый список. Отсоединение контрола оставляет запрос активным, а явная отмена HTTP сохраняет предыдущее содержимое окна. [Модель, IL и наблюдения](../../../reports/topics/documentation-ui-semantics.md#порядок-ответов-отмена-и-присваивание-documents)
