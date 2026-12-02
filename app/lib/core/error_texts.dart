class ErrorCopy {
  const ErrorCopy({
    required this.title,
    required this.body,
    required this.action,
    this.retryable = false,
  });

  final String title;
  final String body;
  final String action;
  final bool retryable;
}

const errorTexts = <String, ErrorCopy>{
  'STORE_DELIVERY_MISMATCH': ErrorCopy(
    title: 'Пакет не прошёл проверку',
    body: 'Apple вернула другое приложение или другую версию.',
    action: 'Этот пакет не будет установлен. Выберите приложение и версию заново.',
  ),
  'STORE_RECOVERY_UNAVAILABLE': ErrorCopy(
    title: 'Нужна полная сборка Reapp',
    body: 'В программе отсутствует компонент повторной загрузки приложений.',
    action: 'Установите полную сборку Reapp и повторите загрузку.',
  ),
  'STORE_RECOVERY_FAILED': ErrorCopy(
    title: 'Не удалось подготовить загрузку',
    body: 'Программа не смогла подготовить компоненты для повторной загрузки у Apple.',
    action: 'Проверьте интернет и свободное место, затем повторите.',
    retryable: true,
  ),
  'STORE_TERMS_REQUIRED': ErrorCopy(
    title: 'Нужно принять условия Apple',
    body: 'Apple остановила загрузку до принятия условий магазина.',
    action: 'Откройте App Store с этим аккаунтом и примите условия, затем повторите загрузку.',
  ),
  'STORE_DEVICE_VERIFICATION_REQUIRED': ErrorCopy(
    title: 'Apple просит подтверждение',
    body: 'Apple не разрешила этому компьютеру повторную загрузку.',
    action: 'Проверьте вход в Apple Account. Автоматическая загрузка остановлена.',
  ),
  'ACCOUNT_BUSY': ErrorCopy(
    title: 'Аккаунт занят',
    body: 'Сейчас идёт загрузка, установка или вход в Apple Account.',
    action: 'Дождитесь завершения или отмените операцию перед сменой аккаунта.',
    retryable: true,
  ),
  'DEVICE_TRANSPORT_UNAVAILABLE': ErrorCopy(
    title: 'Выбранное соединение недоступно',
    body: 'Подключите исходный iPhone тем же способом: по USB или Wi-Fi.',
    action: 'Или закройте завершённую задачу и выберите другое соединение для новой установки.',
    retryable: true,
  ),
  'INVALID_TRANSPORT': ErrorCopy(
    title: 'Не выбрано соединение',
    body: 'Выберите USB или Wi-Fi для этого iPhone.',
    action: 'Выберите телефон заново.',
  ),
  'ACCOUNT_MISMATCH_LIBRARY': ErrorCopy(
    title: 'Пакет скачан другим аккаунтом',
    body: 'Войдите в Apple Account, с которого был скачан этот пакет.',
    action: 'Или скачайте приложение заново с текущего аккаунта.',
  ),
  'DEVICE_BUSY': ErrorCopy(
    title: 'Установка ещё не завершена',
    body:
        'На этот iPhone уже идёт установка или её результат требует проверки.',
    action: 'Проверьте незавершённую установку перед новой попыткой.',
  ),
  'INSTALL_JOURNAL_UNAVAILABLE': ErrorCopy(
    title: 'Не удалось сохранить состояние установки',
    body: 'Проверьте свободное место и доступ к папке данных программы.',
    action:
        'Если установка уже началась, сначала проверьте результат на iPhone.',
  ),
  'INSTALL_JOB_CONFLICT': ErrorCopy(
    title: 'Параметры установки не совпадают',
    body: 'Сохранённая задача относится к другому файлу или телефону.',
    action: 'Закройте завершённую задачу и выберите нужный пакет заново.',
  ),
  'INSTALL_JOB_LIMIT': ErrorCopy(
    title: 'Журнал установок заполнен',
    body: 'Программа не может сохранить новую задачу.',
    action: 'Сохраните журнал и обратитесь за помощью.',
  ),
  'IPA_CHANGED': ErrorCopy(
    title: 'Пакет изменился',
    body: 'Файл изменился во время подготовки установки.',
    action: 'Выберите готовый пакет заново.',
    retryable: true,
  ),
  'RPC_TIMEOUT': ErrorCopy(
    title: 'Нет ответа от ядра',
    body: 'Операция могла продолжиться после обрыва связи.',
    action: 'Проверьте состояние начатой задачи.',
  ),
  'CORE_EXITED': ErrorCopy(
    title: 'Связь с ядром прервана',
    body: 'Ядро завершилось. Результат начатой установки нужно проверить.',
    action: 'Подключитесь снова и проверьте задачу.',
  ),
  'APP_UNAVAILABLE': ErrorCopy(
    title: 'Нет в витрине',
    body: 'Разработчик снял приложение, или его нет в витрине этого аккаунта.',
    action: 'Попробуйте другое приложение или другую версию.',
  ),
  'APP_NOT_OWNED': ErrorCopy(
    title: 'Apple не подтвердила покупку',
    body: 'Этот запрос не получил подтверждения права на загрузку приложения.',
    action: 'Проверьте аккаунт. Если выбран другой, войдите в тот, с которого приложение когда-то ставилось.',
  ),
  'OWNED_BUT_NOT_SERVED': ErrorCopy(
    title: 'Apple не выдала пакет',
    body: 'Apple не вернула файл приложения. По этому ответу нельзя определить наличие покупки и доступность в вашем регионе.',
    action: 'Проверьте, что вошли в аккаунт, с которого скачивали приложение. Если у вас сохранился IPA, добавьте его в библиотеку.',
  ),
  'SESSION_EXPIRED': ErrorCopy(
    title: 'Сессия истекла',
    body: 'Нужно войти в Apple Account снова. Это штатно: сессия живёт в ядерном keyring.',
    action: 'Нажмите «Войти» и войдите заново.',
    retryable: true,
  ),
  'NEEDS_2FA': ErrorCopy(
    title: 'Нужен код',
    body: 'Apple отклонила вход. Если пришёл код — введите его; если кода нет — проверьте пароль.',
    action: 'Введите код в том же экране или нажмите «Кода нет, отменить».',
    retryable: true,
  ),
  'BAD_CREDENTIALS': ErrorCopy(
    title: 'Вход отклонён',
    body: 'Apple отклонила вход. Если пришёл код — проверьте его; если кода нет — проверьте пароль.',
    action:
        'Повторите вход. Неверный пароль и неверный код выглядят одинаково.',
    retryable: true,
  ),
  'TRANSIENT_STORE_ERROR': ErrorCopy(
    title: 'Магазин споткнулся',
    body: 'Apple ответила неизвестной ошибкой. Ядро уже повторило запрос.',
    action: 'Подождите и повторите. Маппинг ipatool про «already exists» здесь неверен.',
    retryable: true,
  ),
  'APPLE_SERVICE_CHANGED': ErrorCopy(
    title: 'Магазин ответил неожиданно',
    body:
        'Ядро не умеет разбирать этот ответ. Возможно, Apple что-то поменяла.',
    action: 'Скопируйте журнал и сохраните сырой вывод.',
  ),
  'SAP_CACHE_DENIED': ErrorCopy(
    title: 'Кэш подписи не записался',
    body: 'Библиотеки Apple скачались, но сохранить их в папке программы Windows не дала.',
    action: 'Поставьте свежую сборку: кэш должен быть в каталоге пользователя.',
    retryable: true,
  ),
  'APPLE_AUTH_UNAVAILABLE': ErrorCopy(
    title: 'Apple не ответила на вход',
    body: 'Сервер входа Apple вернул пустой ответ. Автоматические попытки не помогли.',
    action: 'Подождите минуту и нажмите «Войти» снова.',
    retryable: true,
  ),
  'DEVICE_NOT_FOUND': ErrorCopy(
    title: 'Телефон не найден',
    body: 'Выбранный iPhone сейчас не виден.',
    action: 'Разблокируйте экран. Если кабель вынут, телефон должен быть в той же сети.',
    retryable: true,
  ),
  'DEVICE_LOCKED': ErrorCopy(
    title: 'Телефон заблокирован',
    body: 'Пока экран закрыт, установка не пойдёт.',
    action: 'Разблокируйте iPhone и повторите.',
    retryable: true,
  ),
  'DEVICE_NOT_PAIRED': ErrorCopy(
    title: 'Нет пары с компьютером',
    body: 'Этот Mac/PC ещё не доверен на телефоне.',
    action: 'Разблокируйте iPhone и подтвердите «Доверять».',
  ),
  'ENV_MISSING_DEVICE_STACK': ErrorCopy(
    title: 'USB-служба недоступна',
    body: 'Reapp не может связаться со службой подключения iPhone.',
    action: 'Нажмите «Исправить и проверить». Если не поможет — служба usbmuxd не запущена.',
    retryable: true,
  ),
  'DEVICE_DISCOVERY_FAILED': ErrorCopy(
    title: 'Не удалось проверить подключение',
    body: 'Reapp не получил список доступных iPhone.',
    action: 'Проверьте подключение телефона и повторите проверку.',
    retryable: true,
  ),
  'ACCOUNT_MISMATCH_ON_DEVICE': ErrorCopy(
    title: 'На телефоне другой аккаунт',
    body: 'Пакет поставился или нет, но подпись принадлежит другому Apple Account.',
    action: 'Выйдите из App Store на iPhone и войдите в тот же аккаунт, что в Naga Reapp.',
  ),
  'INSTALL_FAILED': ErrorCopy(
    title: 'Установка не удалась',
    body: 'Устройство отказалось ставить пакет.',
    action: 'Разблокируйте телефон, проверьте кабель, откройте сырой вывод в журнале.',
    retryable: true,
  ),
  'NOT_LOGGED_IN': ErrorCopy(
    title: 'Нет входа',
    body: 'Сессия магазина не найдена в этом процессе. Входить нужно в приложении.',
    action: 'Нажмите «Войти» внизу слева.',
  ),
  'DISK_FULL': ErrorCopy(
    title: 'Мало места на диске',
    body: 'Пакеты бывают по 400+ МБ, загрузка оборвётся на середине.',
    action: 'Освободите место и повторите.',
  ),
  'INVALID_PATH': ErrorCopy(
    title: 'Плохой путь',
    body: 'Файл не найден или путь содержит кириллицу — USB-инструменты её не понимают.',
    action: 'Сохраните пакет в каталог с латинским путём.',
  ),
  'INCOMPATIBLE_OS': ErrorCopy(
    title: 'Не встанет на этот iPhone',
    body: 'Эта версия приложения требует более новую iOS, чем на подключённом телефоне.',
    action: 'Выберите более старую версию.',
  ),
  'CANCELLED': ErrorCopy(
    title: 'Отменено',
    body: 'Операция остановлена.',
    action: 'Можно начать заново.',
    retryable: true,
  ),
  'INTERNAL': ErrorCopy(
    title: 'Сбой ядра',
    body: 'Что-то сломалось на нашей стороне, не у Apple.',
    action: 'Скопируйте журнал. Если написано про pty — вход без терминала не поднялся.',
  ),
};

ErrorCopy copyFor(String code) =>
    errorTexts[code] ??
    ErrorCopy(
      title: 'Неизвестная ошибка',
      body: 'Код $code ядро отдало, а текста для него ещё нет.',
      action: 'Скопируйте журнал.',
    );
