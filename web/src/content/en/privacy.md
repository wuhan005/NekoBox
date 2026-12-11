# NekoBox Privacy Policy

NekoBox (hereinafter referred to as "**the Website**" or "**the Service**") is an anonymous Q&A box website independently developed and operated by an individual developer (E99p1ant, hereinafter referred to as "**we**", "**us**", or "**the Operator**"), without the involvement of any company or corporate entity. We respect and value your personal privacy, always adhere to the principle of **data minimization** when collecting and processing information, **never sell your personal information, and do not integrate commercial advertising or marketing tracking services**.

Before accessing, registering for, or using the Website, please read and understand this Privacy Policy carefully. **Sections concerning important rights and obligations as well as cross-border data storage are highlighted in bold for your attention.** If you do not agree with the contents of this Privacy Policy, please stop using the Website. By continuing to access, register for, or use the Website, you acknowledge that you understand and agree to our processing of your relevant information in accordance with this Policy.

This Privacy Policy will help you understand:

- 1. How We Collect and Use Information
- 2. Use of Local Storage, Cookies, and Similar Technologies
- 3. Data Storage Location, Infrastructure, and Retention Period
- 4. Third-Party Services, Information Sharing, and Public Disclosure
- 5. How We Protect Your Information Security
- 6. How to Manage Your Personal Information
- 7. Notice for Minors
- 8. Updates to This Privacy Policy and Contact Us

# 1. How We Collect and Use Information

## 1.1 Account Registration, Sign-In, and Password Recovery

The Website supports browsing public Q&As and asking anonymous questions, so basic features can be used without registration. When you choose to register or sign in to a NekoBox account, we collect the following information:

- **Registration Information**: The email address, custom domain, display name, and password you voluntarily provide. Your password is stored on the server using a salted hashing algorithm; **we never store your password in plaintext**.
- **Sign-In and Password Recovery**: When you sign in, we verify the email address and password you provide. When you use the "Forgot Password" feature, we use the email address you enter to send a one-time password reset link (valid for 24 hours).
- **Information Expressly Not Collected**: The Website does not require real-name verification, **does not collect your real name, government ID number, or mobile phone number**, and does not offer third-party social account sign-in.

## 1.2 Question Box Configuration and Personal Preferences

After signing in, you can configure the following information on the "Settings" page or in the top navigation bar, which is used to display your question box page and apply your personal preferences:

- **Public Question Box Profile**: Display name, custom domain, box introduction, and uploaded custom avatar and background image;
- **Feature Settings**: New question email notification toggle, anti-harassment settings (whether to allow only registered users to ask questions, and custom blocked words list), and appearance theme preference (Light / Dark / System).

## 1.3 Questions, Answers, and Image Uploads

- **Question and Answer Content**: When you send or answer a question, we store the text content you submit, any attached images, the public/private status, and a system-generated random access token (used to generate the "private question link").
- **Uploaded Image Records**: When you upload an avatar, background image, or Q&A image, we record the original filename, file size, MD5 checksum, storage path, and (when signed in) the uploader's internal account ID.
- **Reply Notification Email (Optional)**: When you actively check "Notify me when answered" on the question page and enter an email address, we use that email address solely to send you one notification email when the question box owner answers that question for the **first time**.
- **Question Association While Signed In**: If you send a question to someone while signed in, the system records your internal account ID **solely to display your sent question history to you under "Questions → Sent"; your account identity is never disclosed to the question box owner or anyone else**.
- **Anti-Abuse IP Logging**: When a question is submitted, to prevent malicious spamming and harassment and to investigate security incidents, the system records the source IP address of the request. This IP address is never displayed publicly.
- **Pixel Board**: Signed-out users can view the board; when signed-in users participate in drawing, the current login session credential is used to verify editing permissions.

## 1.4 Email Notifications

We send transactional emails to an email address you voluntarily provided only in the following scenarios directly related to your account or actions:

- When you initiate a password recovery request;
- When you have enabled "Email" notifications in Question Box settings and receive a new question;
- When you checked the reply notification option and provided an email address while asking a question, and that question receives its first answer.

**We will never send you commercial promotional, advertising, marketing, or survey emails.** You can disable new question email notifications at any time under "Settings → Question Box".

## 1.5 Content Safety Detection (If Enabled)

To prevent the spread of unlawful or non-compliant content, when text content safety detection is enabled on the Website, the text of questions and answers you submit may be sent to a third-party content safety API for automated moderation. The server may cache moderation results together with the corresponding text hash (for up to approximately 1 month) to avoid redundant checks.

## 1.6 Service Operational Logs and Tracing

- To ensure stable website operation, defend against cyberattacks, and diagnose software issues, our servers and network proxies process necessary technical request information, such as source IP address, request path, HTTP method and status code, response latency, error stack traces, and (when signed in) the internal user ID used for troubleshooting.
- **Distributed Tracing**: The Website uses **Uptrace** (based on OpenTelemetry) for server-side distributed tracing and error diagnostics. **Other than this, the Website does not integrate any third-party analytics, user profiling, ad attribution, or behavioral tracking services.**

# 2. Use of Local Storage, Cookies, and Similar Technologies

2.1 **Browser Local Storage (`localStorage`)**: The Website frontend stores your login session credential (Session ID and basic public profile, used to maintain your signed-in state and authenticate API requests via the `Authorization` request header) as well as your appearance theme preference (Light / Dark / System, used to prevent theme flashing on page load) in your browser's `localStorage`. You can clear this local information by clicking "Sign Out" or clearing your browser's site data.

2.2 **Security and Verification Cookies**: The Website's network protection service (Cloudflare) and captcha components (enabled according to site configuration, such as slider captcha or reCAPTCHA / Turnstile) may set necessary security cookies in your browser solely to distinguish legitimate visitors from automated malicious traffic and protect the Website.

2.3 You can manage or clear local storage and cookies through your browser settings, though disabling them may prevent you from staying signed in or completing captcha verification. **We do not use cookies or similar technologies for cross-site behavioral tracking or targeted advertising.**

# 3. Data Storage Location, Infrastructure, and Retention Period

## 3.1 Storage Location and Cross-Border Data Processing

**The Website's core backend servers and database are deployed in Tencent Cloud's Tokyo, Japan region; frontend hosting, CDN acceleration, and network protection are provided by Cloudflare's global edge network; and server-side tracing data is reported to Uptrace.**

**This means that when you access or use the Website, the data you submit and technical request logs will be transmitted, processed, and stored on servers and network nodes located outside Mainland China.** By continuing to use the Website, you acknowledge and consent to the above data storage and cross-border transfer arrangements. We implement reasonable technical measures to protect the security of data during transmission and storage.

## 3.2 Retention Period

- **Account and Q&A Data**: We retain your account profile and Q&A records while you continue using your account and have not deleted the relevant content. Once you delete an individual question, it is no longer displayed or accessible. Once you deactivate (cancel) your account, you can no longer sign in, and your question box page and questions become inaccessible.
- **Temporary Sessions and Tokens**: Server-side login session data is retained in Redis for up to 30 days (and is invalidated earlier upon signing out, changing your password, or resetting your password). Password recovery reset codes are valid for 24 hours and expire automatically.
- **Tracing and Security Logs**: Retained only for the period necessary to diagnose issues, ensure security, or comply with applicable laws and regulations, after which they are automatically purged or overwritten.

# 4. Third-Party Services, Information Sharing, and Public Disclosure

## 4.1 Third-Party Technical Services Actually Used

We do not sell, rent, or share your personal information with third parties for commercial purposes. To support the normal deployment and core functionality of the Website, the following infrastructure and functional service providers may process relevant technical data to the extent necessary:

- **Tencent Cloud (Tokyo, Japan region)**: Provides backend application server and database hosting;
- **Cloudflare**: Provides frontend hosting, CDN acceleration, edge routing, and DDoS / malicious traffic protection;
- **Uptrace**: Provides server-side OpenTelemetry distributed tracing and error monitoring (**no other tracking services are used**);
- **Object Storage and CDN Services**: Used to store and deliver user-uploaded avatars, background images, and images attached to questions and answers;
- **SMTP Email Service**: Used to send transactional emails such as password recovery, new question alerts, and reply notifications;
- **Captcha and Content Safety Detection Services (as configured on the Website)**: Used to prevent bot abuse during sign-up, sign-in, password recovery, and question submission, and to perform compliance checks on question and answer text.

If future product iterations require integrating new third-party services, we will update this Policy or provide notice on the relevant page before offering the corresponding feature.

## 4.2 Public Disclosure and Legal Exceptions

Except for your publicly visible question box profile, public Q&As, and creations on the public Pixel Board, we do not in principle publicly disclose your personal information (such as your email address, password hash, private questions, signed-in asker association data, or source IP address). However, we may provide necessary information as required by law or competent authorities in the following circumstances:

- (1) With your explicit consent;
- (2) To fulfill obligations under applicable laws and regulations, or to respond to lawful requests from judicial authorities, public security organs, or other competent government bodies;
- (3) Where necessary to protect public safety or vital lawful interests such as your life or property or that of others;
- (4) Where necessary to address serious unlawful or non-compliant conduct or to ensure the secure and stable operation of the Website.

## 4.3 Discontinuation of Operations or Change of Maintainer

Because the Website is an independently developed and operated personal project, if we ever plan to discontinue operations or transfer maintenance to another maintainer, we will make reasonable efforts to post advance notice in the "Dev Log" on the homepage or another prominent location, giving you a reasonable window to back up your data via the "Export Data" feature. Upon discontinuation, we will cease collecting information and delete or anonymize retained data.

# 5. How We Protect Your Information Security

5.1 We implement technical measures aligned with standard industry practices to safeguard your data, including site-wide HTTPS encrypted transmission, salted password hashing, automatic invalidation of all prior login sessions upon changing or resetting a password, and strict access controls on databases and servers.

5.2 **Please understand that the Website is independently maintained by an individual developer and that the internet is never 100% secure. Although we make reasonable efforts to protect your information, we cannot guarantee absolute immunity from malicious attacks or unforeseen failures. We strongly advise you to use a unique, strong password not reused on other websites, and to regularly back up your important Q&A records using the "Export Data" feature.**

5.3 In the unfortunate event of a security incident that may affect your personal information, we will investigate and mitigate the impact as promptly as possible upon becoming aware of it, and notify you via website announcement or email regarding the situation and recommended precautions.

5.4 **This Privacy Policy applies solely to the NekoBox website itself.** External websites or services linked from our pages (such as [Feedback](https://support.qq.com/products/293656) and [GitHub](https://github.com/wuhan005/NekoBox) in the footer, or third-party payment platforms referenced on the Support page) are operated independently by their respective third parties and are governed by their own privacy policies. We assume no responsibility for the privacy practices of third-party websites.

# 6. How to Manage Your Personal Information

You can directly manage your personal information using the self-service features provided on the Website:

- **View and Edit Profile Information**: After signing in, go to "Settings → Profile" to view your registered email address (which cannot be changed via self-service) and update your display name or password; go to "Settings → Question Box" and "Settings → Anti-Harassment" to update your box introduction, avatar, background image, email notification toggle, and anti-harassment rules at any time.
- **Manage Questions and Answers**: After signing in, go to the "Questions" page to view "Received" and "Sent". For questions you received, you can open a question's detail page at any time to edit your answer, toggle "Make Public / Make Private", or click "Delete Question" to delete it.
- **Export a Copy of Your Data**: After signing in, go to "Settings → Account" and click "Export My Data" to immediately download an Excel file (`.xlsx`) containing your basic account information (email address, display name, custom domain, box introduction, avatar and background image URLs, and registration timestamp) as well as all questions you received and your answers.
- **Deactivate (Cancel) Your Account**: After signing in, go to "Settings → Account", click "Deactivate My Account", and confirm as prompted to immediately deactivate your account. For specific rules, please refer to the [NekoBox Account Deactivation Agreement](./deactivate-account-terms).
- **Further Deletion Requests or Inquiries**: If you have data deletion requests beyond the self-service features above (for example, wishing to permanently erase historical retained data from a deactivated account or inquire about a privacy matter), please contact us through the feedback channels in the footer. After verifying your ownership of the account, we will assist within a reasonable period.

# 7. Notice for Minors

The Website is a public anonymous Q&A platform intended for general internet users and does not provide services specifically designed for minors. **If you are a minor under the age of 18, please use the Website only with the consent and guidance of your parents or legal guardians, and never disclose sensitive personal information such as your real name, home address, or contact details in questions or answers.** If a guardian discovers that a minor has provided personal information to the Website without consent, please contact us promptly, and we will delete it as soon as possible upon verification.

# 8. Updates to This Privacy Policy and Contact Us

8.1 We may revise this Privacy Policy from time to time in response to feature adjustments, infrastructure changes, or legal and regulatory requirements. Updated versions will be posted directly on this page. For material changes involving processing purposes, storage regions, or third-party tracking services, we will provide notice in the "Dev Log" on the homepage or another prominent location on the Website.

8.2 If you have any questions, suggestions, or privacy-related requests regarding this Privacy Policy, please contact the Operator via [Feedback](https://support.qq.com/products/293656) at the bottom of the Website or through the [GitHub repository](https://github.com/wuhan005/NekoBox). As an individually maintained site, we will review and respond to your feedback as promptly as possible (typically within 15 business days).
