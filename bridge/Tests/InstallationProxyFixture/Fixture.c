// Test-only symbol interposition. No USB, Apple services or accounts are used.
#include "InstallationProxyFixture.h"
#include <pthread.h>
#include <stdatomic.h>
#include <stdlib.h>

struct instproxy_client_private {
    instproxy_status_cb_t callback;
    void *user_data;
    _Atomic int started;
    int fail;
};
static _Atomic int free_count;

instproxy_client_t naga_fixture_create(void) {
    return calloc(1, sizeof(struct instproxy_client_private));
}

int naga_fixture_started(instproxy_client_t client) { return atomic_load(&client->started); }
int naga_fixture_freed(void) { return atomic_load(&free_count); }
void naga_fixture_fail(instproxy_client_t client) { client->fail = 1; }

static void emit(instproxy_client_t client, const char *name) {
    if (!client->callback) return;
    plist_t status = plist_new_dict();
    plist_dict_set_item(status, "Status", plist_new_string(name));
    plist_dict_set_item(status, "PercentComplete", plist_new_uint(25));
    client->callback(NULL, status, client->user_data);
    plist_free(status);
}

void naga_fixture_complete(instproxy_client_t client) { emit(client, "Complete"); }
void naga_fixture_progress(instproxy_client_t client) { emit(client, "Installing"); }

static void *late_callback(void *pointer) {
    // A callback from a C receiver thread while client_free waits for its exit.
    emit(pointer, "Installing");
    emit(pointer, "Complete");
    return NULL;
}

instproxy_error_t instproxy_client_free(instproxy_client_t client) {
    pthread_t receiver;
    if (pthread_create(&receiver, NULL, late_callback, client) != 0) abort();
    pthread_join(receiver, NULL);
    free(client);
    atomic_fetch_add(&free_count, 1);
    return INSTPROXY_E_SUCCESS;
}

static instproxy_error_t start(instproxy_client_t client, instproxy_status_cb_t callback, void *data) {
    if (client->fail) return INSTPROXY_E_CONN_FAILED;
    client->callback = callback;
    client->user_data = data;
    atomic_fetch_add(&client->started, 1);
    return INSTPROXY_E_SUCCESS;
}

#define PATH_COMMAND(name) \
    instproxy_error_t name(instproxy_client_t client, const char *path, plist_t options, \
                          instproxy_status_cb_t callback, void *data) { \
        return start(client, callback, data); \
    }
PATH_COMMAND(instproxy_install)
PATH_COMMAND(instproxy_upgrade)
PATH_COMMAND(instproxy_uninstall)
PATH_COMMAND(instproxy_archive)
PATH_COMMAND(instproxy_restore)
PATH_COMMAND(instproxy_remove_archive)

instproxy_error_t instproxy_browse_with_callback(instproxy_client_t client, plist_t options,
                                                instproxy_status_cb_t callback, void *data) {
    return start(client, callback, data);
}
