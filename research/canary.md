# Canary

Статус 2026-09-20 14:11: **запущен** на слоте A, интервал 6 часов.

```
scripts/install-canary-timer.sh
systemctl --user list-timers restore-canary.timer
```

Следующий тик: 20:11 MSK. Слотов B/C нет — критерий «успешность > 95% на 280
точках» ослаблен (~48 точек за 12 дней). `--purchase` выключен.

Контрольное приложение: CamHi `979100289` (лицензия A, ~67 МБ). Facebook
`284882215` использовать нельзя — `NO_LICENSE`.

Первый цикл:

```
A,auth,OK
A,search,OK,533ms
A,download,OK,4081ms
A,cycle,OK
```

Юнит: `OnUnitActiveSec=6h` в `scripts/systemd/restore-canary.timer`.
`RESTORE_CANARY_SLOT=A` и `RESTORE_CANARY_APP_ID=979100289` в accounts.env.
