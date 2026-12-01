#pragma once
#include <libimobiledevice/installation_proxy.h>

instproxy_client_t naga_fixture_create(void);
int naga_fixture_started(instproxy_client_t client);
void naga_fixture_complete(instproxy_client_t client);
void naga_fixture_progress(instproxy_client_t client);
void naga_fixture_fail(instproxy_client_t client);
int naga_fixture_freed(void);
