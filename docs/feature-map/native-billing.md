# On-site checkout and subscription management

Updated 10 December 2026. What people can do at checkout and in their billing settings, and what keeps payments safe.

`/checkout` displays the server's versioned offer, then opens Stripe's payment step after the user continues. RemoteArc renders the payment layout, order summary (from the order's own totals), errors and Pay button; Stripe renders only the Payment Element, themed to match the dashboard's light and dark modes. An order already open in an older checkout mode keeps that mode until it completes or expires. Card details go directly to Stripe. A bank or wallet may require its own authentication screen. Returning from payment only opens the order's status view: a plan and its Arc usage are granted only once Stripe confirms the payment, never by the return itself.

The page keeps a clear offer/payment step, USD pricing, order identity, monthly allowance and renewal terms around the official component. It never renders imitation wallet buttons. Stripe offers cards, Link, Apple Pay or other eligible methods. Embedded Apple Pay requires a registered payment domain and supported Safari/iOS (currently 17+). A registered domain alone does not establish device eligibility or a successful payment.

Preview builds include a clearly labelled billing demo. Its card fields are disabled and it contacts no payment provider or model. Production builds exclude the demo; the live component always uses the official Stripe SDK.

Settings → Plan & usage → Manage subscription opens details on RemoteArc. Users can cancel renewal at period end, resume renewal before cancellation, update their payment method with Stripe Elements, inspect the ten latest invoices and download an invoice PDF. Change plan uses the existing next-period schedule without charging immediately. Cancelling renewal removes a pending plan change before scheduling cancellation; existing paid access and Arc usage retain their original terms.

Saved Apple Pay/Google Pay cards retain their wallet label and masked card details. A saved Link method displays Link without returning its email or other wallet identity. A method attached to another customer is never exposed.

Prepaid plans with Alipay: Stripe cannot charge an Alipay wallet for a subscription, so Pro and Max can also be bought once for one calendar month or year, without renewal. Buying again extends the running prepaid period; a year's Arc usage arrives month by month; there is no renewal grace; refunds and disputes revoke it as for any payment. Alipay is offered only in mainland China, and a prepaid plan cannot be bought beside a live subscription or under a running higher prepaid plan. Checkout shows the accepted payment methods (Visa, Mastercard, Apple Pay, Google Pay, Link, and Alipay where it is offered) for show only; the person picks a method on Stripe's payment step. The plan renews by default; where Alipay is offered, a link makes the order prepaid and puts Alipay first. Plan & usage shows the end date.

Each order keeps the checkout mode it was created with. Retries reuse the same order, expiry, price version and promotion. Back to offers expires an open order; an order whose outcome is unknown cannot be replaced by a new one.

No payment key is placed in the repository. The Stripe SDK is loaded only when a secure payment form opens.

Renewal changes and plan changes cannot overwrite each other, and a lost response is reconciled against Stripe's current state. Payment-method setup can be retried safely; repeating it never creates a second setup. Billing reads create no customers or purchases. Subscription and payment-method management stay available while Arc is paused.

Validation: automated tests cover owner and mode isolation, stale versions, concurrent cancellation, lost acknowledgements, scheduled-change release, invoice reads, payment-method confirmation and replay, with no receipt or Arc usage side effects. Browser checks cover desktop/mobile × English/Chinese × light/dark, every on-site flow, safe checkout retry, completion status, abandoned orders and payment-method retry. Payments are simulated: these checks make no real payment, customer change or model call.

Primary references: [Stripe embedded Checkout](https://docs.stripe.com/checkout/embedded/quickstart), [Checkout Sessions](https://docs.stripe.com/api/checkout/sessions/create), [cancellation](https://docs.stripe.com/billing/subscriptions/cancel).

Wallet references: [payment domains](https://docs.stripe.com/payments/payment-methods/pmd-registration?dashboard-or-api=api), [dynamic payment methods](https://docs.stripe.com/payments/checkout/payment-methods?payment-ui=embedded-page), [Apple Pay eligibility](https://docs.stripe.com/apple-pay?platform=web).
