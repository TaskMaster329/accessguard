# RADIUS integration

**Status: planned**

VPN and network devices that speak RADIUS will be integrated via a dedicated AccessGuard RADIUS adapter that:

- receives Access-Request
- creates an Approval Engine request
- returns Access-Accept only on APPROVED (fail closed)

No RADIUS accept path is enabled until this module is implemented and tested.
