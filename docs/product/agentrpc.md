# Protocol Documentation
<a name="top"></a>

## Table of Contents

- [pkg/proto/agentrpc.proto](#pkg_proto_agentrpc-proto)
    - [GetPlayerListRequest](#mcing-GetPlayerListRequest)
    - [GetPlayerListResponse](#mcing-GetPlayerListResponse)
    - [GetServerStateRequest](#mcing-GetServerStateRequest)
    - [GetServerStateResponse](#mcing-GetServerStateResponse)
    - [GetStorageUsageRequest](#mcing-GetStorageUsageRequest)
    - [GetStorageUsageResponse](#mcing-GetStorageUsageResponse)
    - [GetTickRateRequest](#mcing-GetTickRateRequest)
    - [GetTickRateResponse](#mcing-GetTickRateResponse)
    - [KickRequest](#mcing-KickRequest)
    - [KickResponse](#mcing-KickResponse)
    - [ReloadRequest](#mcing-ReloadRequest)
    - [ReloadResponse](#mcing-ReloadResponse)
    - [SaveAllFlushRequest](#mcing-SaveAllFlushRequest)
    - [SaveAllFlushResponse](#mcing-SaveAllFlushResponse)
    - [SaveOffRequest](#mcing-SaveOffRequest)
    - [SaveOffResponse](#mcing-SaveOffResponse)
    - [SaveOnRequest](#mcing-SaveOnRequest)
    - [SaveOnResponse](#mcing-SaveOnResponse)
    - [SayRequest](#mcing-SayRequest)
    - [SayResponse](#mcing-SayResponse)
    - [StopRequest](#mcing-StopRequest)
    - [StopResponse](#mcing-StopResponse)
    - [SyncOpsRequest](#mcing-SyncOpsRequest)
    - [SyncOpsResponse](#mcing-SyncOpsResponse)
    - [SyncWhitelistRequest](#mcing-SyncWhitelistRequest)
    - [SyncWhitelistResponse](#mcing-SyncWhitelistResponse)
    - [TellRequest](#mcing-TellRequest)
    - [TellResponse](#mcing-TellResponse)
  
    - [ServerState](#mcing-ServerState)
    - [SyncMode](#mcing-SyncMode)
  
    - [Agent](#mcing-Agent)
  
- [Scalar Value Types](#scalar-value-types)



<a name="pkg_proto_agentrpc-proto"></a>
<p align="right"><a href="#top">Top</a></p>

## pkg/proto/agentrpc.proto



<a name="mcing-GetPlayerListRequest"></a>

### GetPlayerListRequest
GetPlayerListRequest is the request message to execute `/list` via rcon.






<a name="mcing-GetPlayerListResponse"></a>

### GetPlayerListResponse
GetPlayerListResponse is the response message of GetPlayerList.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| online | [int32](#int32) |  | online is the number of players online. |
| max | [int32](#int32) |  | max is the maximum number of players. |
| players | [string](#string) | repeated | players is the names of the players online. |






<a name="mcing-GetServerStateRequest"></a>

### GetServerStateRequest
GetServerStateRequest is the request message to get the state of the server.
It does not use rcon, so it is answered while the server sleeps.
A request fails with Unavailable when the state cannot be determined.






<a name="mcing-GetServerStateResponse"></a>

### GetServerStateResponse
GetServerStateResponse is the response message of GetServerState.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| state | [ServerState](#mcing-ServerState) |  | state is the state of the server process. |






<a name="mcing-GetStorageUsageRequest"></a>

### GetStorageUsageRequest
GetStorageUsageRequest is the request message to get the storage used by the files in the data directory.
It does not use rcon, so it works while the server sleeps.
A request fails if a directory cannot be read, rather than returning a value that is too small.
It fails with Unavailable while another request is still being processed.






<a name="mcing-GetStorageUsageResponse"></a>

### GetStorageUsageResponse
GetStorageUsageResponse is the response message of GetStorageUsage.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| used_bytes | [int64](#int64) |  | used_bytes is the sum of the blocks allocated to the files and directories, like `du`. A file with several hard links is counted once. |






<a name="mcing-GetTickRateRequest"></a>

### GetTickRateRequest
GetTickRateRequest is the request message to get the tick rate of the server via rcon.
The agent executes `/tps`, and `/tick query` if the server does not answer `/tps`.
A request fails with Unimplemented when the server supports neither.






<a name="mcing-GetTickRateResponse"></a>

### GetTickRateResponse
GetTickRateResponse is the response message of GetTickRate.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ticks_per_second | [double](#double) |  | ticks_per_second is the number of ticks per second of the server. It is the 1-minute value that the server measures with `/tps`, or a value converted from the average time per tick of `/tick query`. |






<a name="mcing-KickRequest"></a>

### KickRequest
KickRequest is the request message to execute `/kick` via rcon.
player must be 1 to 36 characters of `A-Z`, `a-z`, `0-9`, `_`, `.`, `&#43;` and `-`.
reason is optional. It must not contain control characters, nor `@` followed by a, e, n, p, r or s,
even inside a word such as `@alice` or `admin@example.com`, because Minecraft would replace it.
reason is at most 256 UTF-16 code units. The whole command is at most 1014 bytes in UTF-8.
A request that breaks these limits fails with InvalidArgument, and a player who is not online with NotFound.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| player | [string](#string) |  | player is the name of the player to kick. |
| reason | [string](#string) |  | reason is shown to the kicked player. Surrounding spaces are removed. It is optional. |






<a name="mcing-KickResponse"></a>

### KickResponse
KickResponse is the response message of Kick.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| output | [string](#string) |  | output is the output of the command. |






<a name="mcing-ReloadRequest"></a>

### ReloadRequest
ReloadRequest is the request message to execute `/reload` via rcon.






<a name="mcing-ReloadResponse"></a>

### ReloadResponse
ReloadResponse is the response message of Reload






<a name="mcing-SaveAllFlushRequest"></a>

### SaveAllFlushRequest







<a name="mcing-SaveAllFlushResponse"></a>

### SaveAllFlushResponse







<a name="mcing-SaveOffRequest"></a>

### SaveOffRequest







<a name="mcing-SaveOffResponse"></a>

### SaveOffResponse







<a name="mcing-SaveOnRequest"></a>

### SaveOnRequest







<a name="mcing-SaveOnResponse"></a>

### SaveOnResponse







<a name="mcing-SayRequest"></a>

### SayRequest
SayRequest is the request message to execute `/say` via rcon.
message must not be empty or contain control characters, nor `@` followed by a, e, n, p, r or s,
even inside a word such as `@alice` or `admin@example.com`, because Minecraft would replace it.
message is at most 256 UTF-16 code units. The whole command is at most 1014 bytes in UTF-8.
A request that breaks these limits fails with InvalidArgument.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| message | [string](#string) |  | message is sent to all players. Surrounding spaces are removed. |






<a name="mcing-SayResponse"></a>

### SayResponse
SayResponse is the response message of Say.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| output | [string](#string) |  | output is the output of the command, which is usually empty. |






<a name="mcing-StopRequest"></a>

### StopRequest
StopRequest is the request message to execute `/save-all flush` and then `/stop` via rcon.
The agent runs this sequence at most once, and the response is returned after the server
has closed the rcon connection, that is, after it has stopped.






<a name="mcing-StopResponse"></a>

### StopResponse
StopResponse is the response message of Stop






<a name="mcing-SyncOpsRequest"></a>

### SyncOpsRequest
SyncOpsRequest is the request message to exec /op or /deop via rcon


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| users | [string](#string) | repeated |  |
| mode | [SyncMode](#mcing-SyncMode) |  |  |






<a name="mcing-SyncOpsResponse"></a>

### SyncOpsResponse
SyncOpsResponse is the response message of SyncOps






<a name="mcing-SyncWhitelistRequest"></a>

### SyncWhitelistRequest
SyncWhitelistRequest is the request message to exec /whitelist via rcon


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| enabled | [bool](#bool) |  |  |
| users | [string](#string) | repeated |  |
| mode | [SyncMode](#mcing-SyncMode) |  |  |






<a name="mcing-SyncWhitelistResponse"></a>

### SyncWhitelistResponse
SyncWhitelistResponse is the response message of SyncWhitelist






<a name="mcing-TellRequest"></a>

### TellRequest
TellRequest is the request message to execute `/tellraw` via rcon.
The player sees the message in the same way as one sent with `/tell`.
player must be 1 to 36 characters of `A-Z`, `a-z`, `0-9`, `_`, `.`, `&#43;` and `-`.
message must not be empty or contain control characters. It is at most 256 UTF-16 code units.
The whole command, which contains the message as JSON, is at most 1014 bytes in UTF-8.
Escaped characters such as U&#43;2028 can exceed it within the limit of the message.
A request that breaks these limits fails with InvalidArgument, and a player who is not online with NotFound.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| player | [string](#string) |  | player is the name of the player to send the message to. |
| message | [string](#string) |  | message is sent to the player. Surrounding spaces are removed. |






<a name="mcing-TellResponse"></a>

### TellResponse
TellResponse is the response message of Tell.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| output | [string](#string) |  | output is the output of the command, which is usually empty. |





 


<a name="mcing-ServerState"></a>

### ServerState
ServerState is the state of the Minecraft server process.

| Name | Number | Description |
| ---- | ------ | ----------- |
| SERVER_STATE_UNSPECIFIED | 0 |  |
| SERVER_STATE_RUNNING | 1 | The process exists. This includes a server that is starting or stopping. |
| SERVER_STATE_SLEEPING | 2 | lazymc has stopped the process. It starts when a player joins. |



<a name="mcing-SyncMode"></a>

### SyncMode
SyncMode tells how a list of users is applied to the server.

| Name | Number | Description |
| ---- | ------ | ----------- |
| SYNC_MODE_MERGE | 0 | Only add the users of the list. It is 0 on purpose: a controller that does not know the field must not remove users. |
| SYNC_MODE_STRICT | 1 | Also remove the users who are not in the list. |


 

 


<a name="mcing-Agent"></a>

### Agent
Agent provides services for MCing.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| Reload | [ReloadRequest](#mcing-ReloadRequest) | [ReloadResponse](#mcing-ReloadResponse) |  |
| SyncWhitelist | [SyncWhitelistRequest](#mcing-SyncWhitelistRequest) | [SyncWhitelistResponse](#mcing-SyncWhitelistResponse) |  |
| SyncOps | [SyncOpsRequest](#mcing-SyncOpsRequest) | [SyncOpsResponse](#mcing-SyncOpsResponse) |  |
| SaveOff | [SaveOffRequest](#mcing-SaveOffRequest) | [SaveOffResponse](#mcing-SaveOffResponse) |  |
| SaveAllFlush | [SaveAllFlushRequest](#mcing-SaveAllFlushRequest) | [SaveAllFlushResponse](#mcing-SaveAllFlushResponse) |  |
| SaveOn | [SaveOnRequest](#mcing-SaveOnRequest) | [SaveOnResponse](#mcing-SaveOnResponse) |  |
| Stop | [StopRequest](#mcing-StopRequest) | [StopResponse](#mcing-StopResponse) |  |
| GetPlayerList | [GetPlayerListRequest](#mcing-GetPlayerListRequest) | [GetPlayerListResponse](#mcing-GetPlayerListResponse) |  |
| GetTickRate | [GetTickRateRequest](#mcing-GetTickRateRequest) | [GetTickRateResponse](#mcing-GetTickRateResponse) |  |
| GetStorageUsage | [GetStorageUsageRequest](#mcing-GetStorageUsageRequest) | [GetStorageUsageResponse](#mcing-GetStorageUsageResponse) |  |
| Kick | [KickRequest](#mcing-KickRequest) | [KickResponse](#mcing-KickResponse) |  |
| Say | [SayRequest](#mcing-SayRequest) | [SayResponse](#mcing-SayResponse) |  |
| Tell | [TellRequest](#mcing-TellRequest) | [TellResponse](#mcing-TellResponse) |  |
| GetServerState | [GetServerStateRequest](#mcing-GetServerStateRequest) | [GetServerStateResponse](#mcing-GetServerStateResponse) |  |

 



## Scalar Value Types

| .proto Type | Notes | C++ | Java | Python | Go | C# | PHP | Ruby |
| ----------- | ----- | --- | ---- | ------ | -- | -- | --- | ---- |
| <a name="double" /> double |  | double | double | float | float64 | double | float | Float |
| <a name="float" /> float |  | float | float | float | float32 | float | float | Float |
| <a name="int32" /> int32 | Uses variable-length encoding. Inefficient for encoding negative numbers – if your field is likely to have negative values, use sint32 instead. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="int64" /> int64 | Uses variable-length encoding. Inefficient for encoding negative numbers – if your field is likely to have negative values, use sint64 instead. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="uint32" /> uint32 | Uses variable-length encoding. | uint32 | int | int/long | uint32 | uint | integer | Bignum or Fixnum (as required) |
| <a name="uint64" /> uint64 | Uses variable-length encoding. | uint64 | long | int/long | uint64 | ulong | integer/string | Bignum or Fixnum (as required) |
| <a name="sint32" /> sint32 | Uses variable-length encoding. Signed int value. These more efficiently encode negative numbers than regular int32s. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="sint64" /> sint64 | Uses variable-length encoding. Signed int value. These more efficiently encode negative numbers than regular int64s. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="fixed32" /> fixed32 | Always four bytes. More efficient than uint32 if values are often greater than 2^28. | uint32 | int | int | uint32 | uint | integer | Bignum or Fixnum (as required) |
| <a name="fixed64" /> fixed64 | Always eight bytes. More efficient than uint64 if values are often greater than 2^56. | uint64 | long | int/long | uint64 | ulong | integer/string | Bignum |
| <a name="sfixed32" /> sfixed32 | Always four bytes. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="sfixed64" /> sfixed64 | Always eight bytes. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="bool" /> bool |  | bool | boolean | boolean | bool | bool | boolean | TrueClass/FalseClass |
| <a name="string" /> string | A string must always contain UTF-8 encoded or 7-bit ASCII text. | string | String | str/unicode | string | string | string | String (UTF-8) |
| <a name="bytes" /> bytes | May contain any arbitrary sequence of bytes. | string | ByteString | str | []byte | ByteString | string | String (ASCII-8BIT) |

