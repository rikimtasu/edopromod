// Included in the dedicated host's CTOS_JOIN_GAME handler. Authenticate the
// local owner first and strip the password before upstream role selection.
static bool ownerJoined = false;
CTOS_JoinGame join;
std::memcpy(&join, pdata, sizeof join);
BufferIO::NullTerminate(join.pass);
wchar_t supplied[20]{};
BufferIO::CopyCharArray(join.pass, supplied);
const auto expected = _wgetenv(ownerJoined ? L"EDOPROMOD_ROOM_PASS" : L"EDOPROMOD_ROOM_OWNER");
if ((!ownerJoined && (!expected || !*expected)) || std::wcscmp(supplied, expected ? expected : L"")) {
    STOC_ErrorMsg error{};
    error.msg = ERRMSG_JOINERROR;
    error.code = 1;
    SendPacketToPlayer(dp, STOC_ERROR_MSG, error);
    return;
}
join.pass[0] = 0;
duel_mode->JoinGame(dp, reinterpret_cast<unsigned char*>(&join), false);
if (dp->game) ownerJoined = true;
