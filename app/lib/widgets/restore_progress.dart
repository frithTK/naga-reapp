import 'package:flutter/material.dart';

import '../app_state.dart';
import '../core/models.dart';
import '../theme.dart';
import 'app_icon.dart';
import 'auth_dialog.dart';
import 'error_card.dart';
import 'naga_button.dart';
import 'naga_mascot.dart';
import 'naga_panel.dart';

class RestoreProgress extends StatelessWidget {
  const RestoreProgress({super.key, required this.state});
  final AppState state;

  @override
  Widget build(BuildContext context) {
    if (state.job == null) return const SizedBox.shrink();
    return ValueListenableBuilder<int>(
      valueListenable: state.jobTick,
      builder: (context, tick, child) {
        final job = state.job;
        if (job == null) return const SizedBox.shrink();
        return Material(
          color: NagaColors.ice.withValues(alpha: 0.78),
          child: Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 480),
              child: NagaPanel(
                padding: const EdgeInsets.all(28),
                child: switch (job.stage) {
                  JobStage.done => _done(context, job),
                  JobStage.failed => _fail(context, job),
                  JobStage.interrupted => _interrupted(context, job),
                  JobStage.cancelled => _cancelled(context, job),
                  _ => _progress(context, job),
                },
              ),
            ),
          ),
        );
      },
    );
  }

  Widget _progress(BuildContext context, InstallJob job) {
    final total = job.total;
    final hasTotal = total > 0 && job.stage == JobStage.downloading;
    final value = hasTotal ? (job.downloaded / total).clamp(0.0, 1.0) : null;
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const Center(child: NagaMascot(pose: NagaPose.progress, height: 140)),
        const SizedBox(height: 12),
        Text(
          job.app.name,
          style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 18),
        ),
        _target(job),
        const SizedBox(height: 8),
        Text(job.message),
        const SizedBox(height: 16),
        LinearProgressIndicator(
          value: value,
          minHeight: 6,
          color: NagaColors.azureDeep,
          backgroundColor: NagaColors.ice,
        ),
        const SizedBox(height: 8),
        Text(
          hasTotal
              ? 'Скачиваем ${formatBytes(job.downloaded)} из ${formatBytes(total)}'
              : (job.stage == JobStage.downloading && job.downloaded > 0
                    ? 'Скачано ${formatBytes(job.downloaded)}'
                    : ''),
          style: const TextStyle(color: NagaColors.muted, fontSize: 13),
        ),
        if (job.speed > 0 && job.stage == JobStage.downloading)
          Text(
            '${formatBytes(job.speed)}/с',
            style: const TextStyle(color: NagaColors.muted, fontSize: 13),
          ),
        if (job.stage == JobStage.installing)
          Align(
            alignment: Alignment.centerRight,
            child: NagaButton(
              label: job.cancelling ? 'Останавливаем…' : 'Отменить',
              kind: NagaButtonKind.ghost,
              onPressed: job.cancelling ? null : state.cancelInstall,
            ),
          ),
        if (job.stage == JobStage.downloading)
          Align(
            alignment: Alignment.centerRight,
            child: Wrap(
              spacing: 8,
              runSpacing: 8,
              alignment: WrapAlignment.end,
              children: [
                NagaButton(
                  label: job.paused ? 'Продолжить' : 'Пауза',
                  kind: NagaButtonKind.ghost,
                  onPressed: job.cancelling
                      ? null
                      : (job.paused
                            ? state.resumeDownload
                            : state.pauseDownload),
                ),
                NagaButton(
                  label: 'Отменить',
                  kind: NagaButtonKind.ghost,
                  onPressed: job.cancelling ? null : state.cancelDownload,
                ),
              ],
            ),
          ),
      ],
    );
  }

  Widget _done(BuildContext context, InstallJob job) {
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        const NagaMascot(pose: NagaPose.success, height: 140),
        const SizedBox(height: 12),
        _target(job),
        Text(
          job.message,
          textAlign: TextAlign.center,
          style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 16),
        ),
        const SizedBox(height: 16),
        Row(
          mainAxisAlignment: MainAxisAlignment.end,
          children: [
            if (job.path != null)
              NagaButton(
                label: 'Открыть папку с пакетом',
                kind: NagaButtonKind.ghost,
                onPressed: () => state.openFolder(job.path!),
              ),
            const SizedBox(width: 8),
            NagaButton(label: 'Хорошо', onPressed: state.dismissJob),
          ],
        ),
      ],
    );
  }

  Widget _target(InstallJob job) {
    final phone = job.phone;
    if (phone == null) {
      final transport = job.installStatus?.transport;
      if (transport != 'usb' && transport != 'network') return const SizedBox.shrink();
      return Text('Соединение: ${transport == 'usb' ? 'USB' : 'Wi-Fi'}',
          style: const TextStyle(color: NagaColors.muted, fontSize: 13));
    }
    final title = phone.model.isNotEmpty
        ? phone.model
        : phone.name.isNotEmpty
        ? phone.name
        : 'iPhone';
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Text(
        [
          'На $title',
          job.transport == 'network' ? 'Wi-Fi' : 'USB',
          if (job.version.metaLabel.isNotEmpty || job.version.versionString.isNotEmpty)
            job.version.metaLabel.isNotEmpty ? job.version.metaLabel : job.version.versionString,
        ].join(' · '),
        style: const TextStyle(color: NagaColors.muted, fontSize: 13),
      ),
    );
  }

  Widget _cancelled(BuildContext context, InstallJob job) => Column(
    mainAxisSize: MainAxisSize.min,
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      const Text(
        'Операция отменена',
        style: TextStyle(fontWeight: FontWeight.w700, fontSize: 18),
      ),
      _target(job),
      const SizedBox(height: 16),
      Align(
        alignment: Alignment.centerRight,
        child: NagaButton(label: 'Закрыть', onPressed: state.dismissJob),
      ),
    ],
  );

  Widget _interrupted(BuildContext context, InstallJob job) {
    final observation = job.installStatus?.observation;
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const Text(
          'Результат установки не подтверждён',
          style: TextStyle(fontWeight: FontWeight.w700, fontSize: 18),
        ),
        _target(job),
        Text(
          job.recovered
              ? 'Подключите исходный iPhone для проверки незавершённой установки. Повторная установка сама не начнётся.'
              : 'Проверьте приложение на выбранном iPhone. Повторная установка сама не начнётся.',
        ),
        if (observation != null) ...[
          const SizedBox(height: 8),
          Text(
            observation['present'] == true
                ? 'Приложение есть на телефоне${observation['version'] is String ? ', версия ${observation['version']}' : ''}. Проверьте запуск и свои данные.'
                : 'При проверке приложение на телефоне не найдено.',
          ),
        ],
        if (job.error != null) ...[
          const SizedBox(height: 8),
          Text(job.error!.message),
        ],
        const SizedBox(height: 16),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            NagaButton(
              label: job.checkingStatus || job.recovering
                  ? 'Проверяем…'
                  : 'Проверить на iPhone',
              onPressed:
                  job.checkingStatus || job.recovering || job.beginPending
                  ? null
                  : state.checkInstallResult,
            ),
            if (job.requestMissing && !job.recovered)
              NagaButton(
                label: 'Повторить запрос',
                kind: NagaButtonKind.ghost,
                onPressed:
                    job.beginPending || job.checkingStatus || job.recovering
                    ? null
                    : state.repeatInstallRequest,
              ),
            if (job.reconciled) ...[
              if (!job.recovered)
                NagaButton(
                  label: 'Установить заново',
                  kind: NagaButtonKind.ghost,
                  onPressed:
                      job.checkingStatus || job.beginPending || job.recovering
                      ? null
                      : state.retryJob,
                ),
              NagaButton(
                label: 'Закрыть',
                kind: NagaButtonKind.ghost,
                onPressed: state.dismissJob,
              ),
            ],
          ],
        ),
      ],
    );
  }

  Widget _fail(BuildContext context, InstallJob job) {
    if (job.interrupted) {
      return Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            job.app.name,
            style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 18),
          ),
          const SizedBox(height: 8),
          const Text('оборвалось'),
          const SizedBox(height: 16),
          Align(
            alignment: Alignment.centerRight,
            child: Wrap(
              spacing: 8,
              children: [
                NagaButton(
                  label: 'Отменить',
                  kind: NagaButtonKind.ghost,
                  onPressed: state.cancelDownload,
                ),
                NagaButton(label: 'Продолжить', onPressed: state.retryJob),
              ],
            ),
          ),
        ],
      );
    }
    final err = job.error;
    final code = err?.code ?? 'INTERNAL';
    final notPurchased = code == 'APP_NOT_OWNED';
    final quiet = notPurchased || code == 'APP_UNAVAILABLE';
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (!quiet) ...[
          const Center(child: NagaMascot(pose: NagaPose.error, height: 120)),
          const SizedBox(height: 8),
        ],
        ErrorCard(
          state: state,
          code: code,
          message: err?.message ?? 'не вышло',
          raw: err?.raw,
          framed: false,
          onRetry: notPurchased ? null : state.retryJob,
          onTryOlder: notPurchased || job.app.appId == 0
              ? null
              : state.tryOlderVersion,
          onLogin: () {
            state.dismissJob();
            showAuthDialog(context, state);
          },
        ),
        const SizedBox(height: 8),
        Align(
          alignment: Alignment.centerRight,
          child: NagaButton(
            label: 'Закрыть',
            kind: NagaButtonKind.ghost,
            onPressed: state.dismissJob,
          ),
        ),
      ],
    );
  }
}
