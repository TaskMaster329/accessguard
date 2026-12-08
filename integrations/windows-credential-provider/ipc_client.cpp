// Minimal TCP JSON IPC client for AccessGuard Agent (127.0.0.1:27321).
#include <winsock2.h>
#include <ws2tcpip.h>
#include <string>
#include <vector>

#pragma comment(lib, "Ws2_32.lib")

namespace accessguard {

struct IpcResult {
  std::string status;
  bool ok() const { return status == "APPROVED"; }
};

inline IpcResult AskApprove(const std::string& username, const std::string& domain, const std::string& authType) {
  IpcResult out;
  out.status = "ERROR";

  WSADATA wsa;
  if (WSAStartup(MAKEWORD(2, 2), &wsa) != 0) {
    return out;
  }

  SOCKET s = socket(AF_INET, SOCK_STREAM, IPPROTO_TCP);
  if (s == INVALID_SOCKET) {
    WSACleanup();
    return out;
  }

  sockaddr_in addr{};
  addr.sin_family = AF_INET;
  addr.sin_port = htons(27321);
  inet_pton(AF_INET, "127.0.0.1", &addr.sin_addr);

  DWORD timeout = 130000;
  setsockopt(s, SOL_SOCKET, SO_RCVTIMEO, (const char*)&timeout, sizeof(timeout));
  setsockopt(s, SOL_SOCKET, SO_SNDTIMEO, (const char*)&timeout, sizeof(timeout));

  if (connect(s, (sockaddr*)&addr, sizeof(addr)) != 0) {
    closesocket(s);
    WSACleanup();
    out.status = "ERROR"; // fail closed
    return out;
  }

  std::string req = "{\"action\":\"approve\",\"username\":\"" + username +
                    "\",\"domain\":\"" + domain + "\",\"auth_type\":\"" + authType +
                    "\",\"source_ip\":\"\"}\n";
  send(s, req.c_str(), (int)req.size(), 0);

  char buf[512];
  int n = recv(s, buf, sizeof(buf) - 1, 0);
  closesocket(s);
  WSACleanup();
  if (n <= 0) {
    return out;
  }
  buf[n] = 0;
  std::string resp(buf);
  auto pos = resp.find("\"status\":\"");
  if (pos != std::string::npos) {
    pos += 10;
    auto end = resp.find('"', pos);
    if (end != std::string::npos) {
      out.status = resp.substr(pos, end - pos);
    }
  }
  return out;
}

} // namespace accessguard
