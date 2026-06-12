import ssl
import sys
sys.path.insert(0, "src")
from pyVim.connect import SmartConnect

ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
ctx.check_hostname = False
ctx.verify_mode = ssl.CERT_NONE

print("Connecting to vcenter01.lra.lan ...")
try:
    si = SmartConnect(host="vcenter01.lra.lan", user="fb", pwd="test", port=443, sslContext=ctx, connectionPoolTimeout=15)
    print("Connected OK")
except Exception as e:
    print(f"Error: {type(e).__name__}: {e}")
print("Done.")
