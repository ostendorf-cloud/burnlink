<!-- Copyright 2026 Simon Ostendorf -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

<script setup lang="ts">
import OperatorAddress from './OperatorAddress.vue'
import OperatorContact from './OperatorContact.vue'
import OperatorLine from './OperatorLine'
import OperatorUnavailable from './OperatorUnavailable.vue'
import { STORAGE, useOperator } from './operator'

// The controller comes from the deployment. A page without an operator shows a status line
// that names nobody. The prerender holds the token operator, so it never shows the line.
const operator = useOperator()

// The English privacy text says what PrivacyTextDe.vue says. The German text is the binding one.
// A change to what the server stores, logs or counts changes both in one commit.
</script>

<template>
  <div class="flex flex-col gap-6 text-text">
    <p class="text-text-muted">
      This English text is a convenience translation. The German version is the legally binding one.
      <a class="text-accent-text hover:underline" href="/de/privacy" lang="de" hreflang="de"
        >View the German version</a
      >
    </p>

    <p class="text-text-muted">
      In short: This website sets no cookies and therefore shows no cookie banner. If you choose the
      language or the colour scheme, your browser keeps that choice in its local storage on your
      device. Your browser encrypts a secret before it reaches us. The key sits in the link after
      the # character and never reaches our server. Your browser loads no third-party services and
      all content only from our own server. We use no advertising services. Our server counts page
      views with our own Umami, which we run on our own hardware in Germany, without a script in
      your browser (see “Visitor statistics with Umami”).
    </p>

    <section class="flex flex-col gap-4">
      <h2 class="text-xl font-semibold text-text">1. Data protection at a glance</h2>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">General information</h3>
        <p>
          The following notes give a simple overview of what happens to your personal data when you
          visit this website. Personal data is any data that can be used to identify you personally.
          For detailed information on data protection, please see the privacy policy below this
          text. How the encryption works is explained on the
          <a class="text-accent-text hover:underline" href="/security">security page</a>.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Data collection on this website</h3>

        <h4 class="font-semibold text-text">
          Who is responsible for data collection on this website?
        </h4>
        <p>
          Data on this website is processed by the website operator. You can find the operator's
          contact details in the section “Note on the controller” in this privacy policy.
        </p>

        <h4 class="font-semibold text-text">How do we collect your data?</h4>
        <p>
          Some data is collected because you give it to us. This can be, for example, data you send
          us by email, an encrypted secret, or the address we should send a notification to.
        </p>
        <p>
          Other data is collected automatically by our IT systems when you visit the website. This
          is mainly technical data (for example browser, operating system or time of the page view).
          This data is collected automatically as soon as you enter the website.
        </p>

        <h4 class="font-semibold text-text">What do we use your data for?</h4>
        <p>
          Part of the data is collected to ensure the website is provided without errors. We store
          an encrypted secret to hand it out exactly once to the recipient. From the page views we
          also create pseudonymous visitor statistics (see “Visitor statistics with Umami”).
        </p>

        <h4 class="font-semibold text-text">What rights do you have regarding your data?</h4>
        <p>
          You have the right at any time to receive information free of charge about the origin,
          recipients and purpose of your stored personal data. You also have the right to request
          that this data is corrected or deleted. If you have given consent to data processing, you
          can withdraw this consent at any time with effect for the future. You also have the right,
          under certain circumstances, to request the restriction of the processing of your personal
          data. In addition, you have the right to lodge a complaint with the competent supervisory
          authority.
        </p>
        <p>You can contact us at any time about this and any other questions on data protection.</p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Analysis tools and third-party tools</h3>
        <p>
          When you visit this website, the pages you open are evaluated statistically. This is done
          with the open-source software Umami, which we run ourselves on our own hardware in
          Germany; no cookies are set for it, no script runs in your browser and no data is passed
          to third parties. We use no advertising services and no third-party tools. You can find
          details in the section “Visitor statistics with Umami”.
        </p>
        <p>
          The only exception to this is the notification that the sender of a secret explicitly asks
          for (see “Notification when a secret is opened”).
        </p>
      </div>
    </section>

    <section class="flex flex-col gap-4">
      <h2 class="text-xl font-semibold text-text">2. Hosting</h2>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Hosting on our own hardware</h3>
        <p>
          We host the content of our website ourselves. The website and the data store in which
          encrypted secrets wait until they are opened run on our own hardware in Germany. There is
          no hosting provider and no processor for the hosting; the data that arises when you visit
          the website (see “Server log files”) is processed on this hardware.
        </p>
        <p>
          The operation is based on Art. 6(1)(f) GDPR. We have a legitimate interest in presenting
          our website as reliably and with as little data as possible.
        </p>
      </div>
    </section>

    <section class="flex flex-col gap-4">
      <h2 class="text-xl font-semibold text-text">
        3. General information and mandatory information
      </h2>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Data protection</h3>
        <p>
          The operators of these pages take the protection of your personal data very seriously. We
          treat your personal data confidentially and in accordance with the statutory data
          protection regulations and this privacy policy.
        </p>
        <p>
          When you use this website, various personal data is collected. Personal data is data with
          which you can be personally identified. This privacy policy explains which data we collect
          and what we use it for. It also explains how and for what purpose this happens.
        </p>
        <p>
          We point out that data transmission on the internet (for example communication by email)
          can have security gaps. Complete protection of data from access by third parties is not
          possible.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 id="responsible" class="text-lg font-semibold text-text">Note on the controller</h3>
        <p>The controller responsible for data processing on this website is:</p>
        <template v-if="operator">
          <OperatorAddress :operator="operator" />
          <OperatorContact :operator="operator" phone-label="Phone" email-label="Email" />
          <OperatorLine field="dataProtection">
            <p>Data protection contact: {{ operator.dataProtection }}</p>
          </OperatorLine>
        </template>
        <OperatorUnavailable
          v-else
          message="The operator details are not available at the moment."
        />
        <p>
          The controller is the natural or legal person who alone or jointly with others decides on
          the purposes and means of the processing of personal data (for example names, email
          addresses or similar).
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Storage period</h3>
        <p>
          Unless a more specific storage period is stated within this privacy policy, your personal
          data stays with us until the purpose of the data processing no longer applies. If you
          assert a legitimate request for deletion or withdraw your consent to data processing, your
          data will be deleted, unless we have other legally permissible reasons for storing your
          personal data (for example tax or commercial retention periods); in the latter case the
          deletion takes place once these reasons no longer apply.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">
          General information on the legal bases of the data processing on this website
        </h3>
        <p>
          If you have consented to the data processing, we process your personal data on the basis
          of Art. 6(1)(a) GDPR or Art. 9(2)(a) GDPR, if special categories of data under Art. 9(1)
          GDPR are processed. In the case of explicit consent to the transfer of personal data to
          third countries, the data processing is also based on Art. 49(1)(a) GDPR. If you have
          consented to the storage of cookies or to the access to information on your device (for
          example via device fingerprinting), the data processing is additionally based on Section
          25(1) TDDDG. Consent can be withdrawn at any time. If your data is required for the
          performance of a contract or for the implementation of pre-contractual measures, we
          process your data on the basis of Art. 6(1)(b) GDPR. We also process your data if this is
          required to comply with a legal obligation, on the basis of Art. 6(1)(c) GDPR. The data
          processing can furthermore be based on our legitimate interest under Art. 6(1)(f) GDPR.
          The legal bases that apply in each individual case are stated in the following paragraphs
          of this privacy policy.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Recipients of personal data</h3>
        <p>
          In the course of our business activities we work with various external parties. In some
          cases this also requires transmitting personal data to these external parties. We only
          pass personal data on to external parties if this is required for the performance of a
          contract, if we are legally obliged to do so (for example passing data on to tax
          authorities), if we have a legitimate interest under Art. 6(1)(f) GDPR in the disclosure,
          or if another legal basis permits the disclosure. When we use processors, we only pass on
          our customers' personal data on the basis of a valid data processing agreement. In the
          case of joint processing, a joint processing agreement is concluded.
        </p>
        <p>
          Data is passed on for the notification that the sender of a secret asks for: when the
          secret is first opened, our server sends a message to the recipient the sender named. That
          is the operator of the webhook address, or, for an email, the operator's mail server and
          the provider of the mailbox (see “Notification when a secret is opened”).
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">
          Withdrawal of your consent to data processing
        </h3>
        <p>
          Many data processing operations are only possible with your express consent. You can
          withdraw consent you have already given at any time. The lawfulness of the data processing
          carried out until the withdrawal remains unaffected by the withdrawal.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">
          Right to object to data collection in special cases and to direct advertising (Art. 21
          GDPR)
        </h3>
        <p class="uppercase">
          If the data processing is based on Art. 6(1)(e) or (f) GDPR, you have the right at any
          time to object to the processing of your personal data on grounds relating to your
          particular situation; this also applies to profiling based on these provisions. The
          respective legal basis on which processing is based can be found in this privacy policy.
          If you object, we will no longer process your personal data concerned, unless we can
          demonstrate compelling legitimate grounds for the processing that override your interests,
          rights and freedoms, or the processing serves the establishment, exercise or defence of
          legal claims (objection under Art. 21(1) GDPR).
        </p>
        <p class="uppercase">
          If your personal data is processed for direct advertising, you have the right to object at
          any time to the processing of personal data concerning you for the purpose of such
          advertising; this also applies to profiling insofar as it is related to such direct
          advertising. If you object, your personal data will subsequently no longer be used for
          direct advertising (objection under Art. 21(2) GDPR).
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">
          Right to lodge a complaint with the competent supervisory authority
        </h3>
        <p>
          In the event of violations of the GDPR, data subjects have the right to lodge a complaint
          with a supervisory authority, in particular in the member state of their habitual
          residence, their place of work or the place of the alleged violation. The right to lodge a
          complaint is without prejudice to any other administrative or judicial remedies.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Right to data portability</h3>
        <p>
          You have the right to have data that we process automatically on the basis of your consent
          or in performance of a contract handed over to you or to a third party in a commonly used,
          machine-readable format. If you request the direct transfer of the data to another
          controller, this will only be done insofar as it is technically feasible.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Access, correction and deletion</h3>
        <p>
          Within the scope of the applicable statutory provisions, you have the right at any time to
          free information about your stored personal data, its origin and recipients and the
          purpose of the data processing and, where applicable, a right to correction or deletion of
          this data. You can contact us at any time about this and any other questions on personal
          data.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Right to restriction of processing</h3>
        <p>
          You have the right to request the restriction of the processing of your personal data. You
          can contact us at any time about this. The right to restriction of processing exists in
          the following cases:
        </p>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>
            If you dispute the accuracy of your personal data stored by us, we usually need time to
            check this. For the duration of the check, you have the right to request the restriction
            of the processing of your personal data.
          </li>
          <li>
            If the processing of your personal data was or is unlawful, you can request the
            restriction of the data processing instead of deletion.
          </li>
          <li>
            If we no longer need your personal data, but you need it to exercise, defend or assert
            legal claims, you have the right to request the restriction of the processing of your
            personal data instead of deletion.
          </li>
          <li>
            If you have lodged an objection under Art. 21(1) GDPR, your interests and ours must be
            weighed. As long as it is not yet clear whose interests prevail, you have the right to
            request the restriction of the processing of your personal data.
          </li>
        </ul>
        <p>
          If you have restricted the processing of your personal data, this data may – apart from
          being stored – only be processed with your consent or to establish, exercise or defend
          legal claims or to protect the rights of another natural or legal person or for reasons of
          important public interest of the European Union or a member state.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">SSL or TLS encryption</h3>
        <p>
          For security reasons and to protect the transmission, for example of your browser's
          requests to us, this site uses SSL or TLS encryption. You can recognise an encrypted
          connection by the browser's address bar changing from “http://” to “https://” and by the
          lock symbol in your browser bar.
        </p>
        <p>
          If SSL or TLS encryption is active, the data you send to us cannot be read by third
          parties.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Objection to advertising emails</h3>
        <p>
          We hereby object to the use of contact details published under the imprint obligation for
          sending advertising and information material that was not expressly requested. The
          operators of the pages expressly reserve the right to take legal action in the event of
          unsolicited sending of advertising information, for example through spam emails.
        </p>
      </div>
    </section>

    <section class="flex flex-col gap-4">
      <h2 class="text-xl font-semibold text-text">4. Data collection on this website</h2>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Cookies</h3>
        <p>
          This website sets no cookies. We therefore do not ask for consent for them and show no
          cookie banner. Our server redirects the addresses of the imprint and the privacy policy
          without a language (/imprint and /privacy) by the language setting your browser sends with
          every request (Accept-Language). If your browser sends a cookie named “govue-language”,
          the server reads that first, but this website never sets it. Nothing is stored on your
          device for this.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Local storage (language and colour scheme)</h3>
        <p>
          If you change the language on the imprint or the privacy policy, your browser keeps this
          choice in its local storage (localStorage) on your device, under the key “{{
            STORAGE.languageKey
          }}”. If you choose the colour scheme with the switch in the header (light, dark or like
          the system), your browser keeps this choice there too, under the key “{{
            STORAGE.themeKey
          }}”. On your next visit your browser reads the colour scheme from there. Neither choice is
          sent to our server. You can delete them in your browser settings. Beyond that, except for
          the databases that the next section on the link and the key names, we currently store no
          other information on your device and access no other information stored there either. We
          also use no device fingerprinting in the browser.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Link and key in the browser</h3>
        <p>
          When you share or open a secret, the secret, its plaintext, the key and a passphrase stay
          in the memory of the open page only and are saved nowhere. When you leave the page, it
          clears them from memory. After a reveal, the page removes the key from the address bar.
          The link itself is in your clipboard, and your browser records it with the key in its
          history when the page loads. Removing the key from the address bar does not delete that
          history entry, so someone with access to your browser can still open a link that was not
          revealed yet.
        </p>
        <p>
          When it loads, the page of a request link (<code>/r/&#123;id&#125;</code>) opens the
          IndexedDB database “burnlink-request-links” in your browser and reads there whether your
          browser holds the key to this request link. If the database is missing, your browser
          creates it at that moment. It holds the keys of the request links you created in this
          browser. The home page writes a key there as soon as you have created a request link. If
          your browser holds the key, the page also opens the database
          “burnlink-request-link-submissions”. It holds the submissions to your request links that
          this browser has fetched. The database stores them decrypted, as text or as file name,
          file type and file data, and anyone with access to this browser profile can read them.
          Both databases stay on your device and are not sent to our server. You can delete them in
          your browser settings, and the keys and the saved submissions are then lost.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Encrypted secrets</h3>
        <p>
          The browser encrypts a secret with the Web Crypto interface before anything is uploaded.
          The key sits in the part of the link after the # character. A browser does not send that
          part to a server. The server therefore receives neither a key nor a plaintext, and no
          passphrase, file name or file content either.
        </p>
        <p>The server stores:</p>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>
            the encrypted data exactly as it arrived, a random id and the time of expiry. The server
            cannot decrypt the data
          </li>
          <li>
            only if the sender asks for a notification: the target address of the notification (see
            “Notification when a secret is opened”)
          </li>
        </ul>
        <p>It is stored in a Redis compatible store (Valkey) that belongs to the service.</p>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>
            The first time a secret is opened, it is handed out and deleted in the same step. A
            second request gets nothing.
          </li>
          <li>
            If it is not opened, it expires with its lifetime. The sender chooses it within limits
            the operator configures. Unless set otherwise, the limits are one minute to seven days,
            and 24 hours applies when none is chosen. The service allows no more than 30 days.
          </li>
          <li>
            An expired secret and an opened one cannot be told apart in the data store. Only the
            logs record that a secret was opened (see “Server log files”).
          </li>
        </ul>
        <p>
          The storage is based on Art. 6(1)(b) GDPR. It is required to carry out the one-time
          handover of the secret that the sender asks for.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Notification when a secret is opened</h3>
        <p>
          The sender can ask for a notification when the secret is opened for the first time. For
          this the sender gives either a webhook address or an email address, never both. The target
          address is personal data if it identifies a person. The following applies.
        </p>
        <h4 class="font-semibold text-text">Webhook</h4>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>
            Only if the sender asks for a notification: the webhook address the sender entered, in
            plain text, under the same id and with the same lifetime as the secret. The server can
            read this address. It may contain personal data. It is deleted when the secret is first
            opened, and at the latest when it expires.
          </li>
          <li>
            When the secret is first opened, the server sends exactly one request to that address,
            with the id of the link and the time it was opened, never the secret. On a failure it
            repeats the request at most twice. The address is not logged.
          </li>
          <li>
            The recipient of the request is the operator of the service the sender chose. It sees
            the id, the time and the internet address our server sends from.
          </li>
        </ul>
        <h4 class="font-semibold text-text">Email</h4>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>
            Only if the operator has set up a mail server and the sender asks for a notification by
            mail: the e-mail address the sender entered, in plain text, under the same id and with
            the same lifetime as the secret. The server can read this address. It is personal data,
            and it may be the address of someone other than the sender. It is deleted when the
            secret is first opened, and at the latest when it expires.
          </li>
          <li>
            When the secret is first opened, the server sends exactly one mail with fixed text to
            that address. It names the id of the link and the time it was opened, never the secret,
            never the link and nothing about the person who opened it. On a failure the server
            repeats the send at most twice.
          </li>
          <li>
            The mail goes through the operator's mail server, only over an encrypted connection.
            That mail server and the provider of the mailbox see the address and the mail. The
            address is not logged.
          </li>
          <li>
            To limit sending (at most three mails per address and a maximum per hour for the whole
            service), the server counts in the service's data store (Redis or Valkey) how many mails
            an address got in the current hour. It counts under a hash value with a secret key held
            by the operator. The address is not in it. The counts are deleted after one hour at
            most. If the data store cannot be reached for the counts, the server sends no mail.
          </li>
        </ul>
        <p>
          The target address is processed on the basis of Art. 6(1)(f) GDPR. We have a legitimate
          interest in delivering the notification the sender asks for and in limiting the sending to
          prevent abuse. The address is stored only briefly for this and used once.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Server log files</h3>
        <p>
          With every request to this website, our application (our web server) automatically writes
          a log line, the application's access log. It records:
        </p>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>time of the request</li>
          <li>
            full-length IP address. Behind the upstream ingress this is the address the ingress
            reports as yours.
          </li>
          <li>
            a random request id assigned by our server, which links the log lines of a single
            request
          </li>
          <li>request method (for example GET)</li>
          <li>
            what was requested, as an internal pattern: for a page view, which page (for example
            “<code>/s/&#123;id&#125;</code>” for the link to a secret), for a request to the
            interface its pattern (for example “<code>/api/v1/secrets/&#123;id&#125;/open</code>”).
            If a request matches no pattern, “unmatched” is recorded. Never the full address that
            was requested, so never the id of a link, and never with parameters
          </li>
          <li>HTTP status code and amount of data transferred</li>
          <li>processing time of the request</li>
        </ul>
        <p>
          The application's access log does not record your device's browser type (user agent) or
          any referrer URL. The health checks of the operation (/healthz and /readyz) are not
          logged.
        </p>
        <p>
          In addition, the upstream ingress (the reverse proxy through which your request reaches
          our application) automatically collects and stores information in its own access log that
          your browser transmits to us. This is:
        </p>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>IP address</li>
          <li>date and time of the server request</li>
          <li>
            request line (the page or file requested with any parameters, request method and
            protocol version)
          </li>
          <li>HTTP status code and amount of data transferred</li>
          <li>browser type and version and operating system used (user agent)</li>
          <li>referrer URL, if your browser transmits it</li>
        </ul>
        <p>
          The request line contains the path. The ingress log therefore contains the id of a link
          when the page behind the link is loaded (<code>/s/&#123;id&#125;</code>) and when the
          secret is opened. It records that and when an id was requested, but never the content of a
          secret. Your browser does not send the key after the # character, so it is in neither log.
        </p>
        <p>This data is not merged with other data sources.</p>
        <p>
          This data is collected on the basis of Art. 6(1)(f) GDPR. The website operator has a
          legitimate interest in the technically error-free presentation, the security and the
          optimisation of its website and in the defence against abuse – the server log files must
          be recorded for this. We process the log data to ensure the operation of the website, to
          analyse errors and to defend against abuse. We have weighed this interest against your
          rights and interests; the data is limited to what is necessary.
        </p>
        <p>
          Both log files, the application's access log and the ingress log, are kept only for a
          limited period and are deleted automatically after 30 days at the latest. The only
          exception to these 30 days: log files whose further retention is necessary for evidence
          purposes are excluded from deletion until the respective incident is finally resolved.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Rate limiting</h3>
        <p>
          To protect our service from overload and abuse, we limit how many requests a single IP
          address can make to the interface for secrets within a short time. For this our server
          counts, for each address, how many requests arrived shortly before; if an address makes
          too many requests, further requests from it are rejected for a short time. For IPv6 it
          counts per network, by the first 64 bits of the address.
        </p>
        <p>
          This counter exists only in the memory of our server. It is not written to disk and not
          passed to third parties. As soon as an address makes no further requests for a while, our
          server discards its counter automatically; no further retention takes place.
        </p>
        <p>
          This rate limit applies to creating a secret, to checking whether it is still there and to
          opening it (addresses under <code>/api/v1/secrets</code>). It does not count page views.
        </p>
        <p>
          The processing is based on Art. 6(1)(f) GDPR. We have a legitimate interest in protecting
          our service from overload and abusive access.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 id="umami" class="text-lg font-semibold text-text">Visitor statistics with Umami</h3>
        <p>
          To understand which content of our website is read and how visitors find us, we create
          visitor statistics with the open-source software Umami. We run Umami ourselves on our own
          hardware in Germany (see “Hosting on our own hardware”). Our website counts page views on
          the server with Umami; the data is not passed to third parties.
        </p>
        <p>
          Umami does not run in your browser: no script is loaded, no cookie is set and nothing is
          stored or read on your device. Instead our web server reports views of a page to Umami,
          with the information your browser sends us with the request anyway:
        </p>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>
            the page viewed as the website's route pattern, not as the requested path and without
            appended parameters (without page title). Every link to a secret is the one entry
            <code>/s/&#123;id&#125;</code> and every request link the one entry
            <code>/r/&#123;id&#125;</code>, never the id
          </li>
          <li>
            origin of the referrer URL (protocol, domain and, where applicable, port, without path
            and parameters), if you come from another website and your browser transmits it
          </li>
          <li>preferred language of your browser (the first one it asks for)</li>
          <li>browser type and version and operating system used (user agent)</li>
          <li>
            IP address, shortened to the network /24 (IPv4) or /48 (IPv6); Umami does not receive
            the full IP address
          </li>
          <li>the host name of this website and the website's id at Umami</li>
        </ul>
        <p>
          From the shortened IP address, Umami derives country, region and city. From the shortened
          IP address, user agent, a secret key and the current month, Umami forms a pseudonymous id
          to group the page views of one visit; the id changes every month. Umami does not store the
          IP address or the full user agent, only the information derived from them (country,
          region, city, browser, operating system) together with the pseudonymous id. The data is
          not merged with other data, and individual visitors are not identified.
        </p>
        <p>
          A page view is counted after an HTML page was delivered successfully (status code 200).
          The link to a secret counts as a page view as soon as the page behind it loads; opening
          the secret does not count. Requests to the interface (<code>/api</code>), redirects, error
          pages, the health and metrics addresses and files such as scripts and images are not
          counted. Also not recorded are requests where your browser sends the “Do Not Track” (DNT)
          or “Global Privacy Control” (GPC) signal, requests your browser only loads in advance,
          requests your browser marks as something other than a page view (for example fetches by a
          script or in an embedded frame), requests by bots and requests from private address
          ranges.
        </p>
        <p>
          The statistics data is deleted automatically after 14 months. It remains in the database
          backups for up to 15 days after that.
        </p>
        <p>
          The processing is based on Art. 6(1)(f) GDPR. We have a legitimate interest in evaluating
          the use of our website statistically to improve our offering, without passing our
          visitors' data on to third parties. We count to understand how the website is used. We
          have weighed this interest against your rights and interests; the data is limited to what
          is necessary. You can object to the processing at any time by enabling “Do Not Track” or
          “Global Privacy Control” in your browser, or by contacting us.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Enquiry by email or phone</h3>
        <p>
          If you contact us by email or phone, your enquiry including all personal data arising from
          it (name, phone number, enquiry) is stored and processed by us for the purpose of handling
          your request. We do not pass this data on without your consent.
        </p>
        <p>
          This data is processed on the basis of Art. 6(1)(b) GDPR if your enquiry is related to the
          performance of a contract or is necessary for the implementation of pre-contractual
          measures. In all other cases the processing is based on our legitimate interest in the
          effective handling of the enquiries addressed to us (Art. 6(1)(f) GDPR) or on your consent
          (Art. 6(1)(a) GDPR) if it was requested; consent can be withdrawn at any time.
        </p>
        <p>
          The data you send us in enquiries stays with us until you ask us to delete it, withdraw
          your consent to storage or the purpose for the data storage no longer applies (for example
          after your request has been handled). Mandatory statutory provisions – in particular
          statutory retention periods – remain unaffected.
        </p>
        <p>
          The links for the phone number and the email address open the phone or mail application of
          your device. This website transmits no data in doing so.
        </p>
      </div>
    </section>
  </div>
</template>
