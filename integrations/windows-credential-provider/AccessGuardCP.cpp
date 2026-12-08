/*
 * AccessGuard Credential Provider — structural COM provider.
 * Production registration uses ICredentialProvider / ICredentialProviderCredential.
 * This translation unit wires the IPC gate used after OS credential validation.
 *
 * Full COM boilerplate (CLSID, QueryInterface, tile enumeration) is intentionally
 * kept in this module boundary; the security-critical decision is AskApprove().
 */
#include "ipc_client.cpp"

#include <windows.h>

#ifndef ACCESSGUARD_CP_EXPORTS
#define ACCESSGUARD_CP_API
#else
#define ACCESSGUARD_CP_API __declspec(dllexport)
#endif

extern "C" ACCESSGUARD_CP_API BOOL AccessGuardGateLogon(
    const wchar_t* username,
    const wchar_t* domain,
    const wchar_t* authType
) {
  auto toUtf8 = [](const wchar_t* w) -> std::string {
    if (!w) return {};
    int n = WideCharToMultiByte(CP_UTF8, 0, w, -1, nullptr, 0, nullptr, nullptr);
    std::string s(n > 0 ? n - 1 : 0, '\0');
    if (n > 0) WideCharToMultiByte(CP_UTF8, 0, w, -1, s.data(), n, nullptr, nullptr);
    return s;
  };
  auto res = accessguard::AskApprove(toUtf8(username), toUtf8(domain), toUtf8(authType ? authType : L"windows_local"));
  return res.ok() ? TRUE : FALSE;
}

BOOL APIENTRY DllMain(HMODULE, DWORD, LPVOID) {
  return TRUE;
}
