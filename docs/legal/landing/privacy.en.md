# Privacy policy

Draft for solobill.de. Not legal advice. The owner reviews the text before it goes live.
The German version is binding.

This policy covers the website solobill.de. The application at app.solobill.de is not covered
here, see section 10.

Markers in the draft:

- `[OPEN: ...]` is a fact the owner must supply.
- `[NOT VERIFIED: ...]` is a statement the code of solobill.de does not prove yet.

## 1. Summary

- This website sets no cookies.
- It loads no third party services and shows no advertising.
- If you change the colour mode or the language, your browser remembers the choice on your
  device.
- We count page views on the server with Umami, without a script and without a cookie.
- If you join the waitlist, we store your email address. We do this only after you confirm by
  email.

`[NOT VERIFIED: "No third party services" holds once the code of the website (folder landing/)
is checked completely. The frontend and server of the website exist. The waitlist API, the
Umami wiring and the real legal texts do not exist yet.]`

`[NOT VERIFIED: "No cookies" holds only while the language choice is kept in local storage. The
storage kind is not decided, see section 4.]`

## 2. Controller

The controller for the processing on this website is:

[Name]
[Street]
[Postal code and city]

Phone: [Phone, if set]
Email: [Email]

The details come from the environment of the deployment (`OPERATOR_*`).

## 3. Hosting

We run the website ourselves, on our own hardware in Germany. There is no hosting provider and
no processor for hosting. We process the data that arises when you open the website on this
hardware.

The legal basis is Art. 6(1)(f) GDPR. Our legitimate interest is a reliable and secure
operation of the website.

`[OPEN: Confirm that solobill.de runs on the same own hardware as ostendorf.tech.]`

## 4. Cookies and local storage

This website sets no cookies. We therefore show no cookie banner.

`[NOT VERIFIED: "No cookies" and "no cookie banner" depend on how the language choice below is
stored. See the marker after the language paragraph.]`

If you choose the colour mode with the switch in the header (light, dark or like the system),
your browser stores the choice in local storage (localStorage) under the key `govue-theme`. The
choice stays on your device and does not go to our server. You can delete it in your browser
settings. It only restores your choice on your next visit.

If you choose a language with the language switch in the header, your browser stores the choice
in local storage (localStorage) under the key `govue-language`. The choice stays on your device
and does not go to our server. You can delete it in your browser settings. It only restores your
choice on your next visit.

`[NOT VERIFIED: Storage kind of the language choice. govue v0.12.0 uses local storage by
default. With the kind "cookie" it sets a cookie named govue-language instead, valid for one year,
only when you pick a language. The server then reads that cookie to send you to your language.
In that case this section, the summary and the statement "no cookie banner" must change.]`

`[OPEN: The owner decides the storage kind of the language choice: local storage or cookie.]`

We read nothing else from your device.

## 5. Server logs

When you open the website, our application writes one log line. It contains:

- the time of the request
- the IP address
- the request method, for example GET or POST
- the route pattern of the request, not the full address with parameters
- the HTTP status code
- the number of bytes sent
- the processing time

The application does not log the browser type (user agent).

The ingress in front of it (the reverse proxy) keeps its own access log. It contains the IP
address, date and time, the request line, the HTTP status code, the number of bytes sent, the
browser type (user agent) and, if your browser sends it, the referrer.

`[NOT VERIFIED: Content of the ingress log for solobill.de. The statement comes from the privacy
policy of ostendorf.tech.]`

We do not merge this data with other data sources.

The legal basis is Art. 6(1)(f) GDPR. We have a legitimate interest in error free and secure
operation and in defending against abuse.

Retention: `[OPEN: Retention of the logs for solobill.de. For ostendorf.tech it is 30 days. The
owner confirms that the same period applies.]`

## 6. Protection against overload

We limit how many requests one IP address may send to the website in a short time. For this the
server counts the requests per address (for IPv6 per network of the first 64 bits). The counter
lives only in working memory. It is not written to disk and not passed to third parties. When an
address stops sending requests, the counter is dropped. The waitlist form may carry a further
limit per IP address. The legal basis is Art. 6(1)(f) GDPR. Our legitimate interest is protection
against overload and abuse.

`[NOT VERIFIED: The limit on the whole website is set in internal/siteserver and applies to
every route (govue frontend). Recheck it when the waitlist API lands. The further limit per IP
address on the waitlist form comes from the govue optin package. The concept plans only a limit
per mailbox for confirmation emails and does not name a limit per IP address.]`

## 7. Visitor statistics with Umami

We count page views with the open source software Umami. No script runs in your browser, no
cookie is set, and nothing is stored on or read from your device. Instead our server reports the
page view to Umami. It reports:

- the page viewed, as a route pattern without parameters
- the referring page (referrer) without path and parameters, if your browser sends it
- the preferred language of your browser
- browser type, browser version and operating system (user agent)
- your IP address, shortened to the /24 network (IPv4) or the /48 network (IPv6)

Umami derives the country, region and city from the shortened IP address. From the shortened IP
address, the user agent, a secret key and the current month, Umami forms a pseudonymous visitor
identifier that groups the page views of one visit. The identifier changes every month. Umami
stores neither the IP address nor the full user agent. It stores only the derived data (country,
region, city, browser, operating system) together with the pseudonymous identifier. We merge
this with no other data and identify no individual visitor.

`[NOT VERIFIED: The derived data and the monthly identifier come from the privacy policy of
ostendorf.tech and the govue analytics code, which documents the geo lookup. Check them against
the Umami instance of solobill.de.]`

`[OPEN: Whether solobill.de uses the same Umami instance as ostendorf.tech, and whether that
instance runs on our own hardware in Germany. The repository does not say. The statement that
no data goes to third parties depends on it.]`

We do not count requests with the signal "Do Not Track" or "Global Privacy Control",
prefetches, bots and requests from private address ranges.

`[NOT VERIFIED: That the website uses govue analytics this way must be checked against the code
of solobill.de. The statements follow the package documentation of govue.]`

Retention of the statistics: `[OPEN: For ostendorf.tech it is 14 months. The owner sets the
period for solobill.de.]`

The legal basis is Art. 6(1)(f) GDPR. Our legitimate interest is a statistical evaluation of
use without passing data to third parties. You can object by switching on "Do Not Track" or
"Global Privacy Control" in your browser or by contacting us.

## 8. Waitlist

You can join a waitlist to learn when solobill launches. The waitlist uses double opt-in.

### Flow

1. You enter your email address, tick the consent box and submit the form.
2. We send you one confirmation email. It contains no advertising.
3. Only when you open the link in that email and submit the confirmation do we mark you as
   confirmed. Merely opening the link changes nothing.
4. After your confirmation we may send you the launch message and product news. This is
   advertising. Every such email contains a link to unsubscribe.

### Stored data

- your email address as you typed it
- the state of the entry (unconfirmed or confirmed)
- the time of your request and the time of your confirmation
- the version of the consent text you saw
- a hint about the language of the page
- while the entry is unconfirmed, a hash of the confirmation link
- per mailbox, a counter of confirmation emails sent. It is stored under a keyed hash (HMAC)
  and holds no address, but it is pseudonymous

`[NOT VERIFIED: govue stores no time of the launch message. The deletion "12 months after the
launch message" must be implemented by the website itself, for example through a deletion time.
The code does not exist yet.]`

We store no IP address, no user agent, no name and no referrer. We log no address and no link
key. We prove the consent with the request time, the confirmation time and the version of the
consent text.

### Retention and deletion

- An unconfirmed entry is deleted 48 hours after the request. A purge job checks this at short
  intervals. `[NOT VERIFIED: Interval of the purge job, govue default: hourly.]`
- A confirmed entry is deleted 12 months after the launch message.
- When you unsubscribe, we delete your entry at once. The only exception is the counter for
  confirmation emails below. Apart from it we keep nothing of your entry. If you sign up again
  later, the entry starts anew.
- The counter for confirmation emails ends with its counting period (48 hours, then at most
  10 minutes after the last email). It outlives an unsubscribe until then. It holds a keyed hash
  and no address. `[NOT VERIFIED: Counting period and gap follow the govue defaults.]`

### Legal basis

We process your address on the basis of your consent under Art. 6(1)(a) GDPR. Consent to
advertising emails also follows from Section 7(2) no. 3 of the German Act against Unfair
Competition (UWG). You can withdraw it at any time with effect for the future, through the link
in every email or by email to [Email]. The lawfulness of the processing before the
withdrawal stays unaffected.

`[OPEN: The consent basis is assumed and not confirmed by the owner.]`

### Protection against abuse of the form

When you submit, your browser solves a small computing task (proof of work). The server does
not store the task. It only keeps a checksum of the solved task in working memory, so that a
solution counts once. It cannot be linked to a person. The form sets no cookie, stores nothing
in the browser and calls no third party. The server also limits the requests to the form per IP
address, see section 6, in working memory. It limits the number of confirmation emails per
mailbox with the counter in the waitlist store described above, which is kept in the database
and not in working memory. The legal basis is Art. 6(1)(f) GDPR. Our legitimate interest is
protection against spam and against third parties receiving unwanted emails.

## 9. Sending emails

We send the confirmation email and later messages from `noreply@solobill.de`. Our application
hands the email to the SMTP service we also use for ostendorf.tech. That service receives your
address and the text of the email.

`[OPEN: Name and operator of the SMTP service. The ostendorf.tech policy says the mail server is
self hosted. The owner confirms whether this holds for this service and whether a data
processing agreement is needed.]`

`[NOT VERIFIED: Whether the service signs emails for solobill.de (DKIM) and whether SPF and
DMARC are set.]`

## 10. Logging in to the application

The button "Log in" leads to app.solobill.de. Clicking it is an ordinary link. This website
sends no data to the application when you do. This policy does not cover the application.

`[NOT VERIFIED: A privacy notice for the application does not exist yet. Issue 165 tracks it.
Add its link here once it is published.]`

## 11. Your rights

You have the following rights against us:

- access to your stored data (Art. 15 GDPR)
- rectification (Art. 16 GDPR)
- erasure (Art. 17 GDPR)
- restriction of processing (Art. 18 GDPR)
- data portability (Art. 20 GDPR)
- objection to processing based on Art. 6(1)(f) GDPR, on grounds relating to your particular
  situation (Art. 21 GDPR)
- withdrawal of consent with effect for the future (Art. 7(3) GDPR)

Contact [Email] for this.

You also have the right to lodge a complaint with a data protection supervisory authority.
`[OPEN: The competent supervisory authority with its address. Proposal: the State Commissioner
for Data Protection and Freedom of Information of North Rhine-Westphalia. The owner confirms.]`

You are not obliged to provide data. Without your email address we cannot put you on the
waitlist. No automated decision making including profiling takes place.

## 12. Encryption

The connection to this website is encrypted with TLS. You can tell by "https://" and the lock
symbol in your browser.

`[NOT VERIFIED: TLS at the ingress for solobill.de. The certificate comes from the cluster.]`

## 13. Changes

We adapt this policy when the website or the law changes.

Date: `[OPEN: Date of publication]`
