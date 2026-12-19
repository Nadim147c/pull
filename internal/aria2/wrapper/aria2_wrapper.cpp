#include "aria2_wrapper.h"

#include <aria2/aria2.h>

#include <cstdlib>
#include <cstring>
#include <deque>
#include <memory>
#include <string>
#include <utility>
#include <vector>

struct a2w_session {
  aria2::Session* session = nullptr;
  std::deque<std::pair<int32_t, uint64_t>> events;
};

namespace {

template <typename F> int32_t guard(F f)
{
  try {
    return f();
  }
  catch (...) {
    return A2W_ERR_EXCEPTION;
  }
}

class Writer {
public:
  void u32(uint32_t v) { le(v, 4); }
  void i32(int32_t v) { le(static_cast<uint32_t>(v), 4); }
  void u64(uint64_t v) { le(v, 8); }
  void i64(int64_t v) { le(static_cast<uint64_t>(v), 8); }
  void str(const std::string& s)
  {
    u32(static_cast<uint32_t>(s.size()));
    buf_.append(s);
  }
  void gids(const std::vector<aria2::A2Gid>& v)
  {
    u32(static_cast<uint32_t>(v.size()));
    for (auto g : v) {
      u64(g);
    }
  }
  void strings(const std::vector<std::string>& v)
  {
    u32(static_cast<uint32_t>(v.size()));
    for (const auto& s : v) {
      str(s);
    }
  }
  void keyVals(const aria2::KeyVals& kv)
  {
    u32(static_cast<uint32_t>(kv.size() * 2));
    for (const auto& p : kv) {
      str(p.first);
      str(p.second);
    }
  }
  void file(const aria2::FileData& f)
  {
    i32(f.index);
    str(f.path);
    i64(f.length);
    i64(f.completedLength);
    i32(f.selected ? 1 : 0);
    u32(static_cast<uint32_t>(f.uris.size()));
    for (const auto& u : f.uris) {
      str(u.uri);
      i32(u.status);
    }
  }
  int32_t finish(uint8_t** out, size_t* out_len) const
  {
    if (!out || !out_len) {
      return A2W_ERR_INVALID;
    }
    void* p = std::malloc(buf_.empty() ? 1 : buf_.size());
    if (!p) {
      return A2W_ERR_EXCEPTION;
    }
    std::memcpy(p, buf_.data(), buf_.size());
    *out = static_cast<uint8_t*>(p);
    *out_len = buf_.size();
    return 0;
  }

private:
  void le(uint64_t v, int n)
  {
    for (int i = 0; i < n; ++i) {
      buf_.push_back(static_cast<char>((v >> (8 * i)) & 0xff));
    }
  }
  std::string buf_;
};

bool readU32(const uint8_t*& p, const uint8_t* end, uint32_t& v)
{
  if (end - p < 4) {
    return false;
  }
  v = static_cast<uint32_t>(p[0]) | static_cast<uint32_t>(p[1]) << 8 |
      static_cast<uint32_t>(p[2]) << 16 | static_cast<uint32_t>(p[3]) << 24;
  p += 4;
  return true;
}

bool readStrings(const uint8_t* p, size_t len, std::vector<std::string>& out)
{
  if (len > 0 && !p) {
    return false;
  }
  const uint8_t* end = p + len;
  uint32_t count;
  if (!readU32(p, end, count)) {
    return false;
  }
  for (uint32_t i = 0; i < count; ++i) {
    uint32_t n;
    if (!readU32(p, end, n) || static_cast<size_t>(end - p) < n) {
      return false;
    }
    out.emplace_back(reinterpret_cast<const char*>(p), n);
    p += n;
  }
  return p == end;
}

bool readKeyVals(const uint8_t* p, size_t len, aria2::KeyVals& out)
{
  std::vector<std::string> flat;
  if (!readStrings(p, len, flat) || flat.size() % 2 != 0) {
    return false;
  }
  for (size_t i = 0; i < flat.size(); i += 2) {
    out.emplace_back(flat[i], flat[i + 1]);
  }
  return true;
}

int onEvent(aria2::Session*, aria2::DownloadEvent event, aria2::A2Gid gid,
            void* userData)
{
  try {
    if (userData) {
      static_cast<a2w_session*>(userData)->events.emplace_back(event, gid);
    }
  }
  catch (...) {
  }
  return 0;
}

using Handle = std::unique_ptr<aria2::DownloadHandle,
                               void (*)(aria2::DownloadHandle*)>;

std::string baseName(const std::string& path)
{
  std::string::size_type end = path.find_last_not_of("/\\");
  if (end == std::string::npos) {
    return "";
  }
  std::string::size_type sep = path.find_last_of("/\\", end);
  std::string name = sep == std::string::npos
                         ? path.substr(0, end + 1)
                         : path.substr(sep + 1, end - sep);
  if (name == "." || name == "..") {
    return "";
  }
  return name;
}

template <typename F>
int32_t withHandle(a2w_session* s, uint64_t gid, F f)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard([&]() -> int32_t {
    Handle h(aria2::getDownloadHandle(s->session, gid),
             aria2::deleteDownloadHandle);
    if (!h) {
      return A2W_ERR_NOT_FOUND;
    }
    return f(*h);
  });
}

} // namespace

int32_t a2w_abi_version(void) { return A2W_ABI_VERSION; }

void a2w_free(void* p) { std::free(p); }

int32_t a2w_library_init(void)
{
  return guard([] { return aria2::libraryInit(); });
}

int32_t a2w_library_deinit(void)
{
  return guard([] { return aria2::libraryDeinit(); });
}

a2w_session* a2w_session_new(const uint8_t* opts, size_t opts_len,
                             int32_t keep_running)
{
  try {
    aria2::KeyVals kv;
    if (!readKeyVals(opts, opts_len, kv)) {
      return nullptr;
    }
    std::unique_ptr<a2w_session> s(new a2w_session());
    aria2::SessionConfig config;
    config.keepRunning = keep_running != 0;
    config.useSignalHandler = false;
    config.downloadEventCallback = onEvent;
    config.userData = s.get();
    s->session = aria2::sessionNew(kv, config);
    if (!s->session) {
      return nullptr;
    }
    return s.release();
  }
  catch (...) {
    return nullptr;
  }
}

int32_t a2w_session_final(a2w_session* s)
{
  if (!s) {
    return A2W_ERR_INVALID;
  }
  int32_t rc = s->session
                   ? guard([&] { return aria2::sessionFinal(s->session); })
                   : 0;
  delete s;
  return rc;
}

int32_t a2w_run_once(a2w_session* s)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard([&] { return aria2::run(s->session, aria2::RUN_ONCE); });
}

int32_t a2w_shutdown(a2w_session* s, int32_t force)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard([&] { return aria2::shutdown(s->session, force != 0); });
}

int32_t a2w_next_event(a2w_session* s, int32_t* event, uint64_t* gid)
{
  if (!s) {
    return A2W_ERR_INVALID;
  }
  if (s->events.empty()) {
    return 0;
  }
  if (event) {
    *event = s->events.front().first;
  }
  if (gid) {
    *gid = s->events.front().second;
  }
  s->events.pop_front();
  return 1;
}

int32_t a2w_add_uri(a2w_session* s, const uint8_t* uris, size_t uris_len,
                    const uint8_t* opts, size_t opts_len, int32_t position,
                    uint64_t* gid)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard([&]() -> int32_t {
    std::vector<std::string> u;
    aria2::KeyVals kv;
    if (!readStrings(uris, uris_len, u) || !readKeyVals(opts, opts_len, kv)) {
      return A2W_ERR_INVALID;
    }
    aria2::A2Gid id = 0;
    int rc = aria2::addUri(s->session, &id, u, kv, position);
    if (gid) {
      *gid = id;
    }
    return rc;
  });
}

int32_t a2w_add_metalink(a2w_session* s, const char* path, const uint8_t* opts,
                         size_t opts_len, int32_t position, uint8_t** out,
                         size_t* out_len)
{
  if (!s || !s->session || !path) {
    return A2W_ERR_INVALID;
  }
  return guard([&]() -> int32_t {
    aria2::KeyVals kv;
    if (!readKeyVals(opts, opts_len, kv)) {
      return A2W_ERR_INVALID;
    }
    std::vector<aria2::A2Gid> ids;
    int rc = aria2::addMetalink(s->session, &ids, path, kv, position);
    if (rc < 0) {
      return rc;
    }
    Writer w;
    w.gids(ids);
    return w.finish(out, out_len);
  });
}

int32_t a2w_add_torrent(a2w_session* s, const char* path, const uint8_t* seeds,
                        size_t seeds_len, const uint8_t* opts, size_t opts_len,
                        int32_t position, uint64_t* gid)
{
  if (!s || !s->session || !path) {
    return A2W_ERR_INVALID;
  }
  return guard([&]() -> int32_t {
    std::vector<std::string> ws;
    aria2::KeyVals kv;
    if (!readStrings(seeds, seeds_len, ws) ||
        !readKeyVals(opts, opts_len, kv)) {
      return A2W_ERR_INVALID;
    }
    aria2::A2Gid id = 0;
    int rc = aria2::addTorrent(s->session, &id, path, ws, kv, position);
    if (gid) {
      *gid = id;
    }
    return rc;
  });
}

int32_t a2w_get_active_download(a2w_session* s, uint8_t** out, size_t* out_len)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard([&] {
    Writer w;
    w.gids(aria2::getActiveDownload(s->session));
    return w.finish(out, out_len);
  });
}

int32_t a2w_remove_download(a2w_session* s, uint64_t gid, int32_t force)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard(
      [&] { return aria2::removeDownload(s->session, gid, force != 0); });
}

int32_t a2w_pause_download(a2w_session* s, uint64_t gid, int32_t force)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard(
      [&] { return aria2::pauseDownload(s->session, gid, force != 0); });
}

int32_t a2w_unpause_download(a2w_session* s, uint64_t gid)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard([&] { return aria2::unpauseDownload(s->session, gid); });
}

int32_t a2w_change_position(a2w_session* s, uint64_t gid, int32_t pos,
                            int32_t how)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard([&]() -> int32_t {
    if (how < aria2::OFFSET_MODE_SET || how > aria2::OFFSET_MODE_END) {
      return A2W_ERR_INVALID;
    }
    return aria2::changePosition(s->session, gid, pos,
                                 static_cast<aria2::OffsetMode>(how));
  });
}

int32_t a2w_change_option(a2w_session* s, uint64_t gid, const uint8_t* opts,
                          size_t opts_len)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard([&]() -> int32_t {
    aria2::KeyVals kv;
    if (!readKeyVals(opts, opts_len, kv)) {
      return A2W_ERR_INVALID;
    }
    return aria2::changeOption(s->session, gid, kv);
  });
}

int32_t a2w_change_global_option(a2w_session* s, const uint8_t* opts,
                                 size_t opts_len)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard([&]() -> int32_t {
    aria2::KeyVals kv;
    if (!readKeyVals(opts, opts_len, kv)) {
      return A2W_ERR_INVALID;
    }
    return aria2::changeGlobalOption(s->session, kv);
  });
}

int32_t a2w_get_global_option(a2w_session* s, const char* name, uint8_t** out,
                              size_t* out_len)
{
  if (!s || !s->session || !name) {
    return A2W_ERR_INVALID;
  }
  return guard([&] {
    Writer w;
    w.str(aria2::getGlobalOption(s->session, name));
    return w.finish(out, out_len);
  });
}

int32_t a2w_get_global_options(a2w_session* s, uint8_t** out, size_t* out_len)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard([&] {
    Writer w;
    w.keyVals(aria2::getGlobalOptions(s->session));
    return w.finish(out, out_len);
  });
}

int32_t a2w_get_global_stat(a2w_session* s, uint8_t** out, size_t* out_len)
{
  if (!s || !s->session) {
    return A2W_ERR_INVALID;
  }
  return guard([&] {
    aria2::GlobalStat st = aria2::getGlobalStat(s->session);
    Writer w;
    w.i32(st.downloadSpeed);
    w.i32(st.uploadSpeed);
    w.i32(st.numActive);
    w.i32(st.numWaiting);
    w.i32(st.numStopped);
    return w.finish(out, out_len);
  });
}

int32_t a2w_get_info(a2w_session* s, uint64_t gid, uint8_t** out,
                     size_t* out_len)
{
  return withHandle(s, gid, [&](aria2::DownloadHandle& h) {
    const int32_t status = h.getStatus();
    const std::string& infoHash = h.getInfoHash();
    const int32_t numFiles = h.getNumFiles();
    std::string displayName;
    if (!infoHash.empty() && status != aria2::DOWNLOAD_COMPLETE &&
        status != aria2::DOWNLOAD_ERROR && status != aria2::DOWNLOAD_REMOVED) {
      displayName = h.getBtMetaInfo().name;
    }
    if (displayName.empty() && numFiles > 0) {
      displayName = baseName(h.getFile(1).path);
    }

    Writer w;
    w.i32(status);
    w.i64(h.getTotalLength());
    w.i64(h.getCompletedLength());
    w.i64(h.getUploadLength());
    w.str(h.getBitfield());
    w.i32(h.getDownloadSpeed());
    w.i32(h.getUploadSpeed());
    w.str(infoHash);
    w.i64(static_cast<int64_t>(h.getPieceLength()));
    w.i32(h.getNumPieces());
    w.i32(h.getConnections());
    w.i32(h.getErrorCode());
    w.gids(h.getFollowedBy());
    w.u64(h.getFollowing());
    w.u64(h.getBelongsTo());
    w.str(h.getDir());
    w.i32(numFiles);
    w.str(displayName);
    return w.finish(out, out_len);
  });
}

int32_t a2w_get_files(a2w_session* s, uint64_t gid, uint8_t** out,
                      size_t* out_len)
{
  return withHandle(s, gid, [&](aria2::DownloadHandle& h) {
    std::vector<aria2::FileData> files = h.getFiles();
    Writer w;
    w.u32(static_cast<uint32_t>(files.size()));
    for (const auto& f : files) {
      w.file(f);
    }
    return w.finish(out, out_len);
  });
}

int32_t a2w_get_file(a2w_session* s, uint64_t gid, int32_t index,
                     uint8_t** out, size_t* out_len)
{
  return withHandle(s, gid, [&](aria2::DownloadHandle& h) -> int32_t {
    if (index < 1 || index > h.getNumFiles()) {
      return A2W_ERR_INVALID;
    }
    Writer w;
    w.file(h.getFile(index));
    return w.finish(out, out_len);
  });
}

int32_t a2w_get_bt_meta_info(a2w_session* s, uint64_t gid, uint8_t** out,
                             size_t* out_len)
{
  return withHandle(s, gid, [&](aria2::DownloadHandle& h) {
    aria2::BtMetaInfoData m = h.getBtMetaInfo();
    Writer w;
    w.u32(static_cast<uint32_t>(m.announceList.size()));
    for (const auto& tier : m.announceList) {
      w.strings(tier);
    }
    w.str(m.comment);
    w.i64(static_cast<int64_t>(m.creationDate));
    w.i32(m.mode);
    w.str(m.name);
    return w.finish(out, out_len);
  });
}

int32_t a2w_get_option(a2w_session* s, uint64_t gid, const char* name,
                       uint8_t** out, size_t* out_len)
{
  if (!name) {
    return A2W_ERR_INVALID;
  }
  return withHandle(s, gid, [&](aria2::DownloadHandle& h) {
    Writer w;
    w.str(h.getOption(name));
    return w.finish(out, out_len);
  });
}

int32_t a2w_get_options(a2w_session* s, uint64_t gid, uint8_t** out,
                        size_t* out_len)
{
  return withHandle(s, gid, [&](aria2::DownloadHandle& h) {
    Writer w;
    w.keyVals(h.getOptions());
    return w.finish(out, out_len);
  });
}
