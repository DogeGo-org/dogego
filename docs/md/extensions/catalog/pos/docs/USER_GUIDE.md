# Point of Sale

A till inside DogeGo. You keep the products, the ticket, and the orders on this node. The customer pays Dogecoin to an address from your wallet.

## What you need

- A DogeGo wallet on this node. Create one under Wallet before the first charge.
- The extension permission `wallet_rpc`. It is on in the catalog package.

## Till

1. Open the extension and choose **Till**.
2. Pick a product and a quantity, then **Add**.
3. **Charge**. DogeGo asks the wallet for a new receive address (`getnewaddress`) and labels it with the order id.
4. The till shows the amount, the status, and the payment address. Copy the address if the customer needs it.
5. The shop checks open orders on its own. **Check payment** runs that check now. The order moves from Waiting to Seen when the full amount is visible, including a payment still in the mempool, and to Paid once it has the confirmations you set (4 by default). The customer screen says paid as soon as the full amount is seen.

The private key stays in the wallet. This extension does not export a key and does not reuse a change address. Each order gets the next BIP44 receive address so a payment can be matched to that sale.

## Products and categories

- **Categories**: each card has a small picture and one Edit button to rename it, change its picture, or remove it. Removing a category keeps the products. The list shows dozens of cards at once.
- **Products**: the Edit button on a card opens a wide form. Category is a searchable dropdown, so a long list stays usable. Set a name, an optional category, a price in DOGE (up to 8 decimal places), and an optional SKU. Product cards also use a small picture so dozens fit on the page.
- The edit form shows the current picture at a readable size. Choosing a new file updates that preview, so you can see how it will look before you save. **Cancel** closes the form and leaves the item as it was. **Save** keeps the change. **Remove** asks for confirmation in a dialog, then deletes the item.
- A picture is optional on a category and on a product. PNG, JPEG, GIF, or WebP, up to 1.5 MiB. Leave the file empty when you save to keep the current picture, or turn on Remove picture.
- Stock is unlimited unless you turn that switch off and enter a count. A paid order reduces the count once. Hidden products stay in the list but are not on the till or the customer screen.

## Customer screen

Settings can start a shop page on this computer, on port 4200 unless you choose another. DogeGo itself accepts the browser. Open the address shown there on the terminal. On this computer, use **Open on this computer**. Customers tap a category, tap a product, set a quantity, and press Checkout. Checkout creates a new wallet receive address, the same way Charge does. The operator ticket is left alone. The payment page shows the QR code, the address with a copy button, and a waiting spinner. As soon as the wallet sees the full amount in the mempool, the customer screen says paid. The back office still waits for the confirmation count before it marks the order Paid.

**Wallet pay button** adds a Pay with a wallet link next to the QR code. Turn it off and the page shows the QR code only.

**Screen colours** chooses Light or Dark. **Main colour** is a hue bar, and the circle beside it shows the colour while you move the bar. Settings save on their own. **Show results** reveals the Results panel and the JSON reply. Leave it off to keep the till quiet.

The page is on the local network. Anyone who can open it can start a sale. They cannot see a private key. The pictures and the page are served by DogeGo, so the extension does not need a Windows firewall prompt.

Turn the screen off in Settings to stop the page. Disabling the extension stops it too. Enabling the extension starts it again when it was left on.

## Orders

The Till and Orders pages update on their own every couple of seconds, so a new sale or a payment shows up without refreshing the dashboard. The Orders page lists every charge: total, status, confirmations, and the address. The address shows the beginning and the end, with a copy button for the full address. Confirmations show as a pie that fills toward 4, the same way Activity does in the wallet. Status becomes Paid when the full amount has arrived and the order has the confirmations set under Settings (4 by default). The customer screen can already say paid while this page still shows Seen and the pie is still filling. You can cancel an order that is not paid. Cancel asks for confirmation in a dialog. Cancelling does not move coins.

Set the shop name and the confirmation count under Settings. Those changes save on their own. Use 0 if this panel should also mark the order Paid as soon as the wallet sees it.

Prices and quantities accept digits only. A price may include one decimal point.
