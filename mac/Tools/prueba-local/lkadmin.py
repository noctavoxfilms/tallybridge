# Llamadas de administración al LiveKit local de desarrollo (devkey/secret, los de «--dev»).
import base64, hashlib, hmac, json, sys, time, urllib.request
def b64(b): return base64.urlsafe_b64encode(b).rstrip(b'=').decode()
def token(room=None):
    h = b64(json.dumps({"alg": "HS256", "typ": "JWT"}).encode())
    now = int(time.time())
    p = b64(json.dumps({"iss": "devkey", "sub": "admin-prueba", "nbf": now - 5, "exp": now + 300,
                        "video": dict({"roomCreate": True, "roomList": True, "roomAdmin": True}, **({"room": room} if room else {}))}).encode())
    s = b64(hmac.new(b"secret", f"{h}.{p}".encode(), hashlib.sha256).digest())
    return f"{h}.{p}.{s}"
def call(method, body):
    req = urllib.request.Request(f"http://127.0.0.1:7880/twirp/livekit.RoomService/{method}", data=json.dumps(body).encode(),
                                 headers={"Authorization": "Bearer " + token(body.get("room")), "Content-Type": "application/json"})
    return json.loads(urllib.request.urlopen(req, timeout=5).read() or b"{}")
cmd = sys.argv[1]
if cmd == "rooms":
    for r in call("ListRooms", {}).get("rooms", []): print(r["name"], r.get("num_participants", 0), r.get("num_publishers", 0))
elif cmd == "participants":
    for p in call("ListParticipants", {"room": sys.argv[2]}).get("participants", []):
        print(p["identity"], [t.get("name") for t in p.get("tracks", [])])
elif cmd == "delete":
    print(call("DeleteRoom", {"room": sys.argv[2]}))
