# Fixed UDP relays

An instance can serve standard and strict routes simultaneously. **Outbound Nodes** opens on **Standard routes**. Select the **Strict routes** tab to manage fixed UDP relays.

## Standard routes

Existing accounts keep their client configuration and outbound bindings. To set up a new VLESS/TLS route, open **Outbound Nodes → Standard routes**:

1. Select **Install / update Xray** if the runtime is missing.
2. Upload the issuing CA under **Configuration and advanced operations** if the remote certificate uses a private CA.
3. Select **Add node → VLESS**. Enter its address, port, UUID, and TLS server name. Select the appropriate CA mode, then save to apply.
4. Verify that the runtime is running and test the node. In **Accounts**, choose **Standard route** and bind the account to the saved node.

## Strict routes

1. In **Outbound Nodes → Strict routes**, add a **WireGuard UDP relay** with the receiver's IPv4 address and UDP port.
2. In **Accounts**, create or edit an account. Select **Strict route · WireGuard UDP relay**, choose the node, and save. Changing the account's route is an explicit operation. A strict route stops forwarding when its bound receiver becomes unavailable.
3. Reopen the account and choose **Export BFT Local profile**. Choose an available local UDP port. The exported JSON is for an independent sing-box instance on the sending device. It contains one UDP listener on `127.0.0.1` and the transport settings for that account. Point the sending WireGuard peer at that loopback listener.
4. Use a server certificate trusted by the sending device. The export uses the first ACME domain or the configured connection address as the TLS name. Supply a TLS name when a manually configured certificate uses a different name. Install any private CA on the sending device through its usual trust configuration. Treat the downloaded JSON as a credential.

A relay changes only when the transport configuration is applied successfully. Changing its endpoint restarts the running transport and briefly interrupts active sessions. Re-export the profile or update the destination in BFT Local after the endpoint changes. The WireGuard private keys remain on the sending and receiving devices.
