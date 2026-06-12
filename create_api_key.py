"""Create a Termix API key via login + API call, bypassing the buggy UI copy button."""

import json
import sys
import urllib.request
import getpass

TERMIX_URL = input("Termix URL (e.g. http://10.0.0.1:8080): ").strip().rstrip("/")

# Bypass proxy for internal connections
opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

print("=== Termix API Key Generator ===\n")
username = input("Termix Username: ").strip()
password = getpass.getpass("Termix Password: ")

# Step 1: Login to get JWT
print("\nLogging in...")
login_data = json.dumps({"username": username, "password": password}).encode()
req = urllib.request.Request(
    f"{TERMIX_URL}/host/db/auth/login",
    data=login_data,
    method="POST",
    headers={"Content-Type": "application/json", "Connection": "close"},
)

try:
    resp = opener.open(req, timeout=15)
    cookie_header = resp.headers.get("Set-Cookie", "")
    jwt = ""
    for part in cookie_header.split(","):
        for segment in part.split(";"):
            segment = segment.strip()
            if segment.startswith("jwt="):
                jwt = segment[4:]
                break
        if jwt:
            break

    if not jwt:
        body = json.loads(resp.read().decode())
        jwt = body.get("token", "")

    if not jwt:
        print("Error: Login succeeded but no JWT token found.")
        sys.exit(1)

    print("Login OK.")
except urllib.error.HTTPError as e:
    print(f"Login failed: HTTP {e.code} - {e.read().decode()}")
    sys.exit(1)

# Step 2: Create API key
print("Creating API key...")
key_data = json.dumps({"name": "termix-importer"}).encode()
req2 = urllib.request.Request(
    f"{TERMIX_URL}/host/db/api-keys",
    data=key_data,
    method="POST",
    headers={
        "Content-Type": "application/json",
        "Cookie": f"jwt={jwt}",
        "Connection": "close",
    },
)

try:
    resp2 = opener.open(req2, timeout=15)
    result = json.loads(resp2.read().decode())
    token = result.get("token", "")
    if token:
        print(f"\n{'='*70}")
        print(f"API Key: {token}")
        print(f"{'='*70}")
        print(f"Length: {len(token)} chars (should be 68)")
        print("\nCopy the full key above and paste it into Termix Importer.")
    else:
        print(f"Unexpected response: {json.dumps(result, indent=2)}")
except urllib.error.HTTPError as e:
    print(f"Failed to create key: HTTP {e.code} - {e.read().decode()}")
    sys.exit(1)
