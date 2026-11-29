# Fixed UDP relays

1. In **Outbound Nodes**, add a **WireGuard UDP relay** with the receiver's IPv4 address and UDP port.
2. In **Accounts**, create or edit an account. Select **WireGuard UDP relay**, choose the node, and save. Review the separate runtime bindings listed in **Outbound Nodes** before moving any existing accounts.
3. Reopen the account and choose **Export BFT Local profile**. Choose an available local UDP port. The exported JSON is for an independent sing-box instance on the sending device. It contains one UDP listener on `127.0.0.1` and the transport settings for that account. Point the sending WireGuard peer at that loopback listener.
4. Use a server certificate trusted by the sending device. The export uses the first ACME domain or the configured connection address as the TLS name. Supply a TLS name when a manually configured certificate uses a different name. Install any private CA on the sending device through its usual trust configuration. Treat the downloaded JSON as a credential.

A relay changes only when the transport configuration is applied successfully. Changing its endpoint restarts the running transport and briefly interrupts active sessions. Re-export the profile or update the destination in BFT Local after the endpoint changes. The WireGuard private keys remain on the sending and receiving devices.
