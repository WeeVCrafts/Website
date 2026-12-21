# WeevCrafts QA • Android phone checklist

**This APK uses the live WeevCrafts site.** It works away from the Mac with Wi-Fi or mobile data. No Docker, USB debugging or development server is needed. The app does not work fully offline. Account and shopping actions are enabled. Sign-ins, saved items, carts and purchases affect your real account. Use only your own account. Never place a dummy order, submit a fake return or enter a test payment on the live site.

**Preview r9xLRFdr** was signed locally with the Android development key. Install only the file from the private handoff. Do not distribute it. This preview predates the final staff finance navigation change. Staff must skip the manual refund form and use the established review process. The latest local source now links to the review queues.

## Install and check the logger

1. Transfer **WeevCrafts-QA-arm64.apk** privately to your Android phone. Open it from Files. If needed, allow this file manager to install apps for this installation only, then turn the permission off again. Keep Play Protect enabled. The QA app should install separately. If it offers to replace the normal WeevCrafts app, cancel.
2. Open **WeevCrafts QA**. Look for a QA button on the screen edge. Tap it. Confirm the build label says **live** and check for launch and HTTP entries. **Move QA** switches sides if it covers a control. **Close** returns to the app.
3. Keep the [live website](https://weevcrafts.com/) available in your phone browser for comparisons. Use the same account, item, variant and delivery location. Private sessions and guest bags are separate. Refresh both sides before reporting a mismatch.
4. Use the usual email or username and password if you choose to sign in. The separate QA package has no production Firebase registration. Google sign-in, push notifications and verified links need the registered app for final verification. Do not use an unfamiliar login page.

## First pass • about 15 minutes

- [ ] **Launch.** Open, close and reopen twice. Check splash, logo, colors, fonts, images, bottom navigation and Android Back. Flag blank screens, repeated navigation or endless loading.
- [ ] **Browse.** Open a home collection, maker directory, maker details and product. Verify the right item opens. Return to the listing and check scroll position, images and loading speed.
- [ ] **Stock and layout.** Compare a long product title, discount, price, wishlist icon and stock label on home, search, maker and product screens. Check narrow cards, large font size and increased display size. Check that no label covers another control. Compare availability with the website. If available, check an out-of-stock item cannot be purchased.
- [ ] **Search.** Try part of a visible name, a nonsense query, then clear it. Test categories, both price sort directions, each price band and the in-stock filter individually and together. Check whether clearing filters restores results. Compare the same query on the website. Record mismatches. Unreleased filter changes may depend on the local backend.
- [ ] **Product.** Swipe photos, change variants where present and compare price, stock, description, maker, shipping and return terms. Tap quantity controls at the minimum and maximum. Check the displayed quantity cannot exceed stock.
- [ ] **Connectivity.** On a browse screen with no changes pending, tap QA → Clear. Enable airplane mode and disable Wi-Fi. Try a new search. Expect a recoverable error. Reconnect and retry. Reopen QA and check for a network failure followed by a successful response. Save this deliberate failure separately. Never interrupt payment or order submission.
- [ ] **Resume.** Lock the phone, wait two minutes, unlock, switch apps and return. Check the selected product, navigation and keyboard. Note crashes, unexpected sign-outs, severe lag, battery drain or heat.

## Account and shopping • only for actions you intend on your live account

- [ ] **Account.** Confirm password masking, keyboard dismissal, sign-in, profile and session continuity after closing and reopening. Check your orders and saved addresses display correctly. Do not include personal details in screenshots.
- [ ] **Wishlist.** Save an item you want, refresh the website and check it appears. Remove it on the website if desired, then refresh the app. Check the heart and saved count agree.
- [ ] **Bag.** Note original contents. Add one available item and verify its variant, quantity, price, subtotal and badge. Refresh the website. Change quantity there and reopen the phone bag. Restore the original bag if desired. Check for duplicates and stale totals.
- [ ] **Checkout.** For a real shopping journey, check address selection, delivery estimate, offers, fees and total. Go back before confirming unless you actually intend to buy. If a genuine payment is uncertain, check order history and your bank before any retry. Never send payment data in the report.
- [ ] **Orders and support.** Open your own order details and compare dates, tracking, status and return eligibility. Check blank and loading states. Do not send test tickets, refunds or returns. Seller or staff users can compare their own authorized dashboards read-only. Leave inventory, roles and operational decisions unchanged.
- [ ] **Sign out.** Press Back, reopen and verify private details are no longer accessible. Do not sign out if you cannot sign back in.

## Accessibility and reporting

- [ ] Try light and dark system settings, larger text, gesture navigation and TalkBack. Check the keyboard never hides the last field or submit action. Restore your settings. Move the QA button and recheck any overlap.
- [ ] For each issue, tap **QA → Share**. Review the text and share privately. After a crash, reopen immediately before clearing storage or reinstalling. If the app will not reopen, send the exact local time, last action and visible symptom. For a repeatable issue, preserve the original report, clear the log, reproduce once, then share the new report.
- [ ] Mark each section PASSED, FAILED, BLOCKED or NOT TESTED. Use the template below. Crop screenshots to hide names, addresses, order IDs and account details. Never share passwords, OTPs, full phone logs or payment screens.

| Field | Record |
|---|---|
| Device | Model, Android version, font size, network |
| Context | QA build label, time and time zone, screen, signed in or guest |
| Steps | Numbered taps, expected and actual behavior, frequency |
| Evidence | QA text, cropped screenshot and website comparison |

The last 120 request, lifecycle and JavaScript events and a short extract of uncaught Android exceptions are available on the device when captured. Times are UTC. Request entries contain groups, HTTP status and duration. They omit raw URLs, headers and bodies. No automatic QA log upload or remote Sentry reporting is enabled. Handled errors, freezes, process kills and early crashes may leave no entry. Sharing creates a temporary copy. Clearing the event history does not recall exported files.

**Separate local checks remain required.** Synthetic transactions, payment retries, shipping, email delivery, role changes, recovery and web/mobile parity against the unreleased Docker backend belong in the isolated final test, along with iOS and physical-device integrations.
