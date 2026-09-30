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
  'APP_UNAVAILABLE': ErrorCopy(
    title: 'Нет в витрине',
    body: 'Разработчик снял приложение, или его нет в витрине этого аккаунта.',
    action: 'Попробуйте другое приложение или другую версию.',
  ),
  'APP_NOT_OWNED': ErrorCopy(
    title: 'На этой учётке нет покупки',
    body:
        'Naga Reapp ставит только то, что уже покупалось на Apple Account. Это приложение на текущем входе не значится.',
    action: 'Войдите в аккаунт, с которого приложение когда-то ставилось.',
  ),
  'OWNED_BUT_NOT_SERVED': ErrorCopy(
    title: 'Лицензия есть, пакет не отдают',
    body:
        'Apple отвечает успехом, но список версий пуст. Это не «приложения нет» — так ведёт себя volumeStore примерно для двух из трёх живых приложений.',
    action: 'Запишите исход в журнал. Другой путь загрузки в этой версии ещё не подключён.',
  ),
  'SESSION_EXPIRED': ErrorCopy(
    title: 'Сессия истекла',
    body: 'Нужно войти в Apple Account снова. Это штатно: сессия живёт в ядерном keyring.',
    action: 'Нажмите «Войти» и войдите заново.',
    retryable: true,
  ),
  'NEEDS_2FA': ErrorCopy(
    title: 'Нужен код',
    body:
        'Apple отклонила вход. Если пришёл код — введите его; если кода нет — проверьте пароль.',
    action: 'Введите код в том же экране или нажмите «Кода нет, отменить».',
    retryable: true,
  ),
  'BAD_CREDENTIALS': ErrorCopy(
    title: 'Вход отклонён',
    body:
        'Apple отклонила вход. Если пришёл код — проверьте его; если кода нет — проверьте пароль.',
    action: 'Повторите вход. Неверный пароль и неверный код выглядят одинаково.',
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
    body: 'Ядро не умеет разбирать этот ответ. Возможно, Apple что-то поменяла.',
    action: 'Скопируйте журнал и сохраните сырой вывод.',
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
    title: 'USB-служба не запущена',
    body: 'Ядро не может поговорить с телефоном: нет сокета usbmuxd.',
    action: 'Нажмите «Исправить и проверить». Если не поможет — служба usbmuxd не запущена.',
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
