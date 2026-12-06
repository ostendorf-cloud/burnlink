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

// The German privacy text follows the ostendorf.tech text in order and wording. It differs where
// burnlink does something else: it stores encrypted secrets, it can notify a third party, and it
// sets no cookie. Every sentence about what the server stores, logs or counts is checked against
// internal/store, internal/webapp/secrets, internal/notify and cmd/burnlink. PrivacyTextEn.vue
// says the same. A change to what the server stores, logs or counts changes both in one commit.
</script>

<template>
  <div class="flex flex-col gap-6 text-text">
    <p class="text-text-muted">Rechtlich verbindlich ist die deutsche Fassung.</p>

    <p class="text-text-muted">
      Kurz vorab: Diese Website setzt keine Cookies und zeigt deshalb kein Cookie-Banner. Wenn Sie
      die Sprache oder die Farbdarstellung wählen, speichert Ihr Browser diese Wahl in seinem
      lokalen Speicher auf Ihrem Gerät. Ein Geheimnis verschlüsselt Ihr Browser, bevor es zu uns
      gelangt. Der Schlüssel steht im Link hinter dem Zeichen # und erreicht unseren Server nie. Ihr
      Browser lädt keine Dienste von Drittanbietern und alle Inhalte ausschließlich von unserem
      eigenen Server. Wir setzen keine Werbedienste ein. Seitenaufrufe zählt unser Server mit
      unserem eigenen Umami, das wir auf eigener Hardware in Deutschland betreiben, ohne Skript in
      Ihrem Browser (siehe „Besucherstatistik mit Umami“).
    </p>

    <section class="flex flex-col gap-4">
      <h2 class="text-xl font-semibold text-text">1. Datenschutz auf einen Blick</h2>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Allgemeine Hinweise</h3>
        <p>
          Die folgenden Hinweise geben einen einfachen Überblick darüber, was mit Ihren
          personenbezogenen Daten passiert, wenn Sie diese Website besuchen. Personenbezogene Daten
          sind alle Daten, mit denen Sie persönlich identifiziert werden können. Ausführliche
          Informationen zum Thema Datenschutz entnehmen Sie unserer unter diesem Text aufgeführten
          Datenschutzerklärung. Wie die Verschlüsselung funktioniert, steht auf der
          <a class="text-accent-text hover:underline" href="/security">Sicherheitsseite</a>.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Datenerfassung auf dieser Website</h3>

        <h4 class="font-semibold text-text">
          Wer ist verantwortlich für die Datenerfassung auf dieser Website?
        </h4>
        <p>
          Die Datenverarbeitung auf dieser Website erfolgt durch den Websitebetreiber. Dessen
          Kontaktdaten können Sie dem Abschnitt „Hinweis zur verantwortlichen Stelle“ in dieser
          Datenschutzerklärung entnehmen.
        </p>

        <h4 class="font-semibold text-text">Wie erfassen wir Ihre Daten?</h4>
        <p>
          Ihre Daten werden zum einen dadurch erhoben, dass Sie uns diese mitteilen. Hierbei kann es
          sich z. B. um Daten handeln, die Sie uns per E-Mail senden, um ein verschlüsseltes
          Geheimnis oder um die Adresse, an die wir eine Benachrichtigung senden sollen.
        </p>
        <p>
          Andere Daten werden automatisch beim Besuch der Website durch unsere IT-Systeme erfasst.
          Das sind vor allem technische Daten (z. B. Internetbrowser, Betriebssystem oder Uhrzeit
          des Seitenaufrufs). Die Erfassung dieser Daten erfolgt automatisch, sobald Sie diese
          Website betreten.
        </p>

        <h4 class="font-semibold text-text">Wofür nutzen wir Ihre Daten?</h4>
        <p>
          Ein Teil der Daten wird erhoben, um eine fehlerfreie Bereitstellung der Website zu
          gewährleisten. Ein verschlüsseltes Geheimnis speichern wir, um es genau einmal an den
          Empfänger auszuliefern. Aus den Seitenaufrufen erstellen wir außerdem eine pseudonyme
          Besucherstatistik (siehe „Besucherstatistik mit Umami“).
        </p>

        <h4 class="font-semibold text-text">Welche Rechte haben Sie bezüglich Ihrer Daten?</h4>
        <p>
          Sie haben jederzeit das Recht, unentgeltlich Auskunft über Herkunft, Empfänger und Zweck
          Ihrer gespeicherten personenbezogenen Daten zu erhalten. Sie haben außerdem ein Recht, die
          Berichtigung oder Löschung dieser Daten zu verlangen. Wenn Sie eine Einwilligung zur
          Datenverarbeitung erteilt haben, können Sie diese Einwilligung jederzeit für die Zukunft
          widerrufen. Außerdem haben Sie das Recht, unter bestimmten Umständen die Einschränkung der
          Verarbeitung Ihrer personenbezogenen Daten zu verlangen. Des Weiteren steht Ihnen ein
          Beschwerderecht bei der zuständigen Aufsichtsbehörde zu.
        </p>
        <p>
          Hierzu sowie zu weiteren Fragen zum Thema Datenschutz können Sie sich jederzeit an uns
          wenden.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Analyse-Tools und Tools von Drittanbietern</h3>
        <p>
          Beim Besuch dieser Website werden die aufgerufenen Seiten statistisch ausgewertet. Das
          geschieht mit der Open-Source-Software Umami, die wir selbst auf eigener Hardware in
          Deutschland betreiben; es werden dafür keine Cookies gesetzt, kein Skript in Ihrem Browser
          ausgeführt und keine Daten an Dritte übermittelt. Werbedienste und Tools von
          Drittanbietern setzen wir nicht ein. Details finden Sie im Abschnitt „Besucherstatistik
          mit Umami“.
        </p>
        <p>
          Die einzige Ausnahme von der Weitergabe an Dritte ist die Benachrichtigung, die der
          Absender eines Geheimnisses ausdrücklich wünscht (siehe „Benachrichtigung beim Abruf“).
        </p>
      </div>
    </section>

    <section class="flex flex-col gap-4">
      <h2 class="text-xl font-semibold text-text">2. Hosting</h2>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Hosting auf eigener Hardware</h3>
        <p>
          Wir hosten die Inhalte unserer Website selbst. Die Website und der Datenspeicher, in dem
          verschlüsselte Geheimnisse bis zu ihrem Abruf liegen, werden auf eigener Hardware in
          Deutschland betrieben. Einen Hosting-Anbieter und einen Auftragsverarbeiter für das
          Hosting gibt es nicht; die beim Besuch der Website anfallenden Daten (siehe
          „Server-Log-Dateien“) werden auf dieser Hardware verarbeitet.
        </p>
        <p>
          Der Betrieb erfolgt auf Grundlage von Art. 6 Abs. 1 lit. f DSGVO. Wir haben ein
          berechtigtes Interesse an einer möglichst zuverlässigen und datensparsamen Darstellung
          unserer Website.
        </p>
      </div>
    </section>

    <section class="flex flex-col gap-4">
      <h2 class="text-xl font-semibold text-text">
        3. Allgemeine Hinweise und Pflichtinformationen
      </h2>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Datenschutz</h3>
        <p>
          Die Betreiber dieser Seiten nehmen den Schutz Ihrer persönlichen Daten sehr ernst. Wir
          behandeln Ihre personenbezogenen Daten vertraulich und entsprechend den gesetzlichen
          Datenschutzvorschriften sowie dieser Datenschutzerklärung.
        </p>
        <p>
          Wenn Sie diese Website benutzen, werden verschiedene personenbezogene Daten erhoben.
          Personenbezogene Daten sind Daten, mit denen Sie persönlich identifiziert werden können.
          Die vorliegende Datenschutzerklärung erläutert, welche Daten wir erheben und wofür wir sie
          nutzen. Sie erläutert auch, wie und zu welchem Zweck das geschieht.
        </p>
        <p>
          Wir weisen darauf hin, dass die Datenübertragung im Internet (z. B. bei der Kommunikation
          per E-Mail) Sicherheitslücken aufweisen kann. Ein lückenloser Schutz der Daten vor dem
          Zugriff durch Dritte ist nicht möglich.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 id="responsible" class="text-lg font-semibold text-text">
          Hinweis zur verantwortlichen Stelle
        </h3>
        <p>Die verantwortliche Stelle für die Datenverarbeitung auf dieser Website ist:</p>
        <template v-if="operator">
          <OperatorAddress :operator="operator" />
          <OperatorContact :operator="operator" phone-label="Telefon" email-label="E-Mail" />
          <OperatorLine field="dataProtection">
            <p>Datenschutzbeauftragter: {{ operator.dataProtection }}</p>
          </OperatorLine>
        </template>
        <OperatorUnavailable
          v-else
          message="Die Angaben zum Betreiber sind derzeit nicht verfügbar."
        />
        <p>
          Verantwortliche Stelle ist die natürliche oder juristische Person, die allein oder
          gemeinsam mit anderen über die Zwecke und Mittel der Verarbeitung von personenbezogenen
          Daten (z. B. Namen, E-Mail-Adressen o. Ä.) entscheidet.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Speicherdauer</h3>
        <p>
          Soweit innerhalb dieser Datenschutzerklärung keine speziellere Speicherdauer genannt
          wurde, verbleiben Ihre personenbezogenen Daten bei uns, bis der Zweck für die
          Datenverarbeitung entfällt. Wenn Sie ein berechtigtes Löschersuchen geltend machen oder
          eine Einwilligung zur Datenverarbeitung widerrufen, werden Ihre Daten gelöscht, sofern wir
          keine anderen rechtlich zulässigen Gründe für die Speicherung Ihrer personenbezogenen
          Daten haben (z. B. steuer- oder handelsrechtliche Aufbewahrungsfristen); im letztgenannten
          Fall erfolgt die Löschung nach Fortfall dieser Gründe.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">
          Allgemeine Hinweise zu den Rechtsgrundlagen der Datenverarbeitung auf dieser Website
        </h3>
        <p>
          Sofern Sie in die Datenverarbeitung eingewilligt haben, verarbeiten wir Ihre
          personenbezogenen Daten auf Grundlage von Art. 6 Abs. 1 lit. a DSGVO bzw. Art. 9 Abs. 2
          lit. a DSGVO, sofern besondere Datenkategorien nach Art. 9 Abs. 1 DSGVO verarbeitet
          werden. Im Falle einer ausdrücklichen Einwilligung in die Übertragung personenbezogener
          Daten in Drittstaaten erfolgt die Datenverarbeitung außerdem auf Grundlage von Art. 49
          Abs. 1 lit. a DSGVO. Sofern Sie in die Speicherung von Cookies oder in den Zugriff auf
          Informationen in Ihr Endgerät (z. B. via Device-Fingerprinting) eingewilligt haben,
          erfolgt die Datenverarbeitung zusätzlich auf Grundlage von § 25 Abs. 1 TDDDG. Die
          Einwilligung ist jederzeit widerrufbar. Sind Ihre Daten zur Vertragserfüllung oder zur
          Durchführung vorvertraglicher Maßnahmen erforderlich, verarbeiten wir Ihre Daten auf
          Grundlage des Art. 6 Abs. 1 lit. b DSGVO. Des Weiteren verarbeiten wir Ihre Daten, sofern
          diese zur Erfüllung einer rechtlichen Verpflichtung erforderlich sind auf Grundlage von
          Art. 6 Abs. 1 lit. c DSGVO. Die Datenverarbeitung kann ferner auf Grundlage unseres
          berechtigten Interesses nach Art. 6 Abs. 1 lit. f DSGVO erfolgen. Über die jeweils im
          Einzelfall einschlägigen Rechtsgrundlagen wird in den folgenden Absätzen dieser
          Datenschutzerklärung informiert.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Empfänger von personenbezogenen Daten</h3>
        <p>
          Im Rahmen unserer Geschäftstätigkeit arbeiten wir mit verschiedenen externen Stellen
          zusammen. Dabei ist teilweise auch eine Übermittlung von personenbezogenen Daten an diese
          externen Stellen erforderlich. Wir geben personenbezogene Daten nur dann an externe
          Stellen weiter, wenn dies im Rahmen einer Vertragserfüllung erforderlich ist, wenn wir
          gesetzlich hierzu verpflichtet sind (z. B. Weitergabe von Daten an Steuerbehörden), wenn
          wir ein berechtigtes Interesse nach Art. 6 Abs. 1 lit. f DSGVO an der Weitergabe haben
          oder wenn eine sonstige Rechtsgrundlage die Datenweitergabe erlaubt. Beim Einsatz von
          Auftragsverarbeitern geben wir personenbezogene Daten unserer Kunden nur auf Grundlage
          eines gültigen Vertrags über Auftragsverarbeitung weiter. Im Falle einer gemeinsamen
          Verarbeitung wird ein Vertrag über gemeinsame Verarbeitung geschlossen.
        </p>
        <p>
          Eine Weitergabe geschieht bei der Benachrichtigung, die der Absender eines Geheimnisses
          wünscht: Beim ersten Öffnen sendet unser Server eine Nachricht an die Stelle, die der
          Absender angegeben hat. Das ist der Betreiber der angegebenen Webhook-Adresse oder, bei
          einer E-Mail, der Mailserver des Betreibers und der Anbieter des Postfachs (siehe
          „Benachrichtigung beim Abruf“).
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">
          Widerruf Ihrer Einwilligung zur Datenverarbeitung
        </h3>
        <p>
          Viele Datenverarbeitungsvorgänge sind nur mit Ihrer ausdrücklichen Einwilligung möglich.
          Sie können eine bereits erteilte Einwilligung jederzeit widerrufen. Die Rechtmäßigkeit der
          bis zum Widerruf erfolgten Datenverarbeitung bleibt vom Widerruf unberührt.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">
          Widerspruchsrecht gegen die Datenerhebung in besonderen Fällen sowie gegen Direktwerbung
          (Art. 21 DSGVO)
        </h3>
        <p class="uppercase">
          Wenn die Datenverarbeitung auf Grundlage von Art. 6 Abs. 1 lit. e oder f DSGVO erfolgt,
          haben Sie jederzeit das Recht, aus Gründen, die sich aus Ihrer besonderen Situation
          ergeben, gegen die Verarbeitung Ihrer personenbezogenen Daten Widerspruch einzulegen; dies
          gilt auch für ein auf diese Bestimmungen gestütztes Profiling. Die jeweilige
          Rechtsgrundlage, auf denen eine Verarbeitung beruht, entnehmen Sie dieser
          Datenschutzerklärung. Wenn Sie Widerspruch einlegen, werden wir Ihre betroffenen
          personenbezogenen Daten nicht mehr verarbeiten, es sei denn, wir können zwingende
          schutzwürdige Gründe für die Verarbeitung nachweisen, die Ihre Interessen, Rechte und
          Freiheiten überwiegen oder die Verarbeitung dient der Geltendmachung, Ausübung oder
          Verteidigung von Rechtsansprüchen (Widerspruch nach Art. 21 Abs. 1 DSGVO).
        </p>
        <p class="uppercase">
          Werden Ihre personenbezogenen Daten verarbeitet, um Direktwerbung zu betreiben, so haben
          Sie das Recht, jederzeit Widerspruch gegen die Verarbeitung Sie betreffender
          personenbezogenen Daten zum Zwecke derartiger Werbung einzulegen; dies gilt auch für das
          Profiling, soweit es mit solcher Direktwerbung in Verbindung steht. Wenn Sie
          widersprechen, werden Ihre personenbezogenen Daten anschließend nicht mehr zum Zwecke der
          Direktwerbung verwendet (Widerspruch nach Art. 21 Abs. 2 DSGVO).
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">
          Beschwerderecht bei der zuständigen Aufsichtsbehörde
        </h3>
        <p>
          Im Falle von Verstößen gegen die DSGVO steht den Betroffenen ein Beschwerderecht bei einer
          Aufsichtsbehörde, insbesondere in dem Mitgliedstaat ihres gewöhnlichen Aufenthalts, ihres
          Arbeitsplatzes oder des Orts des mutmaßlichen Verstoßes zu. Das Beschwerderecht besteht
          unbeschadet anderweitiger verwaltungsrechtlicher oder gerichtlicher Rechtsbehelfe.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Recht auf Datenübertragbarkeit</h3>
        <p>
          Sie haben das Recht, Daten, die wir auf Grundlage Ihrer Einwilligung oder in Erfüllung
          eines Vertrags automatisiert verarbeiten, an sich oder an einen Dritten in einem gängigen,
          maschinenlesbaren Format aushändigen zu lassen. Sofern Sie die direkte Übertragung der
          Daten an einen anderen Verantwortlichen verlangen, erfolgt dies nur, soweit es technisch
          machbar ist.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Auskunft, Berichtigung und Löschung</h3>
        <p>
          Sie haben im Rahmen der geltenden gesetzlichen Bestimmungen jederzeit das Recht auf
          unentgeltliche Auskunft über Ihre gespeicherten personenbezogenen Daten, deren Herkunft
          und Empfänger und den Zweck der Datenverarbeitung und ggf. ein Recht auf Berichtigung oder
          Löschung dieser Daten. Hierzu sowie zu weiteren Fragen zum Thema personenbezogene Daten
          können Sie sich jederzeit an uns wenden.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Recht auf Einschränkung der Verarbeitung</h3>
        <p>
          Sie haben das Recht, die Einschränkung der Verarbeitung Ihrer personenbezogenen Daten zu
          verlangen. Hierzu können Sie sich jederzeit an uns wenden. Das Recht auf Einschränkung der
          Verarbeitung besteht in folgenden Fällen:
        </p>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>
            Wenn Sie die Richtigkeit Ihrer bei uns gespeicherten personenbezogenen Daten bestreiten,
            benötigen wir in der Regel Zeit, um dies zu überprüfen. Für die Dauer der Prüfung haben
            Sie das Recht, die Einschränkung der Verarbeitung Ihrer personenbezogenen Daten zu
            verlangen.
          </li>
          <li>
            Wenn die Verarbeitung Ihrer personenbezogenen Daten unrechtmäßig geschah/geschieht,
            können Sie statt der Löschung die Einschränkung der Datenverarbeitung verlangen.
          </li>
          <li>
            Wenn wir Ihre personenbezogenen Daten nicht mehr benötigen, Sie sie jedoch zur Ausübung,
            Verteidigung oder Geltendmachung von Rechtsansprüchen benötigen, haben Sie das Recht,
            statt der Löschung die Einschränkung der Verarbeitung Ihrer personenbezogenen Daten zu
            verlangen.
          </li>
          <li>
            Wenn Sie einen Widerspruch nach Art. 21 Abs. 1 DSGVO eingelegt haben, muss eine Abwägung
            zwischen Ihren und unseren Interessen vorgenommen werden. Solange noch nicht feststeht,
            wessen Interessen überwiegen, haben Sie das Recht, die Einschränkung der Verarbeitung
            Ihrer personenbezogenen Daten zu verlangen.
          </li>
        </ul>
        <p>
          Wenn Sie die Verarbeitung Ihrer personenbezogenen Daten eingeschränkt haben, dürfen diese
          Daten – von ihrer Speicherung abgesehen – nur mit Ihrer Einwilligung oder zur
          Geltendmachung, Ausübung oder Verteidigung von Rechtsansprüchen oder zum Schutz der Rechte
          einer anderen natürlichen oder juristischen Person oder aus Gründen eines wichtigen
          öffentlichen Interesses der Europäischen Union oder eines Mitgliedstaats verarbeitet
          werden.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">SSL- bzw. TLS-Verschlüsselung</h3>
        <p>
          Diese Seite nutzt aus Sicherheitsgründen und zum Schutz der Übertragung, etwa der Anfragen
          Ihres Browsers an uns, eine SSL- bzw. TLS-Verschlüsselung. Eine verschlüsselte Verbindung
          erkennen Sie daran, dass die Adresszeile des Browsers von „http://“ auf „https://“
          wechselt und an dem Schloss-Symbol in Ihrer Browserzeile.
        </p>
        <p>
          Wenn die SSL- bzw. TLS-Verschlüsselung aktiviert ist, können die Daten, die Sie an uns
          übermitteln, nicht von Dritten mitgelesen werden.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Widerspruch gegen Werbe-E-Mails</h3>
        <p>
          Der Nutzung von im Rahmen der Impressumspflicht veröffentlichten Kontaktdaten zur
          Übersendung von nicht ausdrücklich angeforderter Werbung und Informationsmaterialien wird
          hiermit widersprochen. Die Betreiber der Seiten behalten sich ausdrücklich rechtliche
          Schritte im Falle der unverlangten Zusendung von Werbeinformationen, etwa durch
          Spam-E-Mails, vor.
        </p>
      </div>
    </section>

    <section class="flex flex-col gap-4">
      <h2 class="text-xl font-semibold text-text">4. Datenerfassung auf dieser Website</h2>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Cookies</h3>
        <p>
          Diese Website setzt keine Cookies. Deshalb fragen wir dafür keine Einwilligung ab und
          zeigen kein Cookie-Banner an. Die Adressen des Impressums und der Datenschutzerklärung
          ohne Sprachangabe (/imprint und /privacy) leitet unser Server anhand der Spracheinstellung
          weiter, die Ihr Browser bei jeder Anfrage mitsendet (Accept-Language). Sendet Ihr Browser
          ein Cookie namens „govue-language“, wertet der Server zuerst dieses aus, doch diese
          Website setzt es nie. Dafür wird nichts bei Ihnen gespeichert.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">
          Lokaler Speicher (Sprache und Farbdarstellung)
        </h3>
        <p>
          Wenn Sie auf dem Impressum oder der Datenschutzerklärung die Sprache wechseln, speichert
          Ihr Browser diese Wahl im lokalen Speicher (localStorage) auf Ihrem Gerät, unter dem
          Schlüssel „{{ STORAGE.languageKey }}“. Wenn Sie über den Schalter in der Kopfzeile die
          Farbdarstellung wählen (hell, dunkel oder wie das System), speichert Ihr Browser auch
          diese Wahl dort, unter dem Schlüssel „{{ STORAGE.themeKey }}“. Beim nächsten Besuch liest
          Ihr Browser die Farbdarstellung dort wieder aus. Beide Wahlen werden nicht an unseren
          Server gesendet. Sie können sie in den Einstellungen Ihres Browsers löschen. Darüber
          hinaus speichern wir zurzeit, außer in den Datenbanken, die der folgende Abschnitt zu Link
          und Schlüssel nennt, keine weiteren Informationen in Ihrem Endgerät und greifen auch auf
          keine anderen dort gespeicherten Informationen zu. Wir setzen auch kein
          Device-Fingerprinting im Browser ein.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Link und Schlüssel im Browser</h3>
        <p>
          Beim Teilen und Öffnen eines Geheimnisses bleiben das Geheimnis, sein Klartext, der
          Schlüssel und eine Passphrase nur im Arbeitsspeicher der geöffneten Seite und werden
          nirgends gespeichert. Beim Verlassen der Seite löscht sie diese Inhalte aus dem
          Arbeitsspeicher. Nach dem Öffnen entfernt die Seite den Schlüssel aus der Adresszeile. Der
          Link selbst steht in der Zwischenablage, und Ihr Browser zeichnet ihn beim Laden der Seite
          samt Schlüssel in seinem Verlauf auf. Das Entfernen aus der Adresszeile löscht diesen
          Verlaufseintrag nicht. Ein noch nicht geöffneter Link kann daher von jemandem mit Zugriff
          auf Ihren Browser geöffnet werden.
        </p>
        <p>
          Die Seite eines Anfrage-Links (<code>/r/&#123;id&#125;</code>) öffnet beim Laden die
          IndexedDB-Datenbank „burnlink-request-links“ in Ihrem Browser und liest dort, ob Ihr
          Browser den Schlüssel zu diesem Anfrage-Link hält. Fehlt die Datenbank, legt Ihr Browser
          sie dabei an. Sie enthält die Schlüssel der Anfrage-Links, die Sie in diesem Browser
          erstellt haben. Die Startseite schreibt einen Schlüssel dorthin, sobald Sie einen
          Anfrage-Link erstellt haben. Hält Ihr Browser den Schlüssel, öffnet die Seite außerdem die
          Datenbank „burnlink-request-link-submissions“. Sie enthält die Einsendungen zu Ihren
          Anfrage-Links, die dieser Browser abgerufen hat. Die Datenbank speichert sie
          entschlüsselt, als Text oder als Dateiname, Dateityp und Dateidaten, und jeder mit Zugriff
          auf dieses Browserprofil kann sie lesen. Beide Datenbanken bleiben auf Ihrem Gerät und
          werden nicht an unseren Server gesendet. Sie können sie in den Einstellungen Ihres
          Browsers löschen, dann gehen die Schlüssel und die gespeicherten Einsendungen verloren.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Verschlüsselte Geheimnisse</h3>
        <p>
          Der Browser verschlüsselt ein Geheimnis mit der Web-Crypto-Schnittstelle, bevor etwas
          hochgeladen wird. Der Schlüssel steht in dem Teil des Links nach dem Zeichen #. Ein
          Browser sendet diesen Teil nicht an einen Server. Der Server erhält deshalb weder einen
          Schlüssel noch einen Klartext, auch keine Passphrase, keinen Dateinamen und keinen
          Dateiinhalt.
        </p>
        <p>Der Server speichert:</p>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>
            die verschlüsselten Daten genau so, wie sie ankamen, eine zufällige Kennung und den
            Zeitpunkt des Ablaufs. Der Server kann die Daten nicht entschlüsseln
          </li>
          <li>
            nur wenn der Absender eine Benachrichtigung wünscht: die Zieladresse der
            Benachrichtigung (siehe „Benachrichtigung beim Abruf“)
          </li>
        </ul>
        <p>Gespeichert wird in einem Redis-kompatiblen Speicher (Valkey), der zum Dienst gehört.</p>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>
            Beim ersten Öffnen wird ein Geheimnis in demselben Schritt ausgeliefert und gelöscht.
            Ein zweiter Abruf erhält nichts.
          </li>
          <li>
            Wird es nicht geöffnet, läuft es mit seiner Lebensdauer ab. Der Absender wählt sie
            innerhalb der Grenzen, die der Betreiber einstellt. Ohne andere Einstellung liegen diese
            bei einer Minute bis sieben Tagen, und ohne Wahl gelten 24 Stunden. Mehr als 30 Tage
            lässt der Dienst nicht zu.
          </li>
          <li>
            Abgelaufene und geöffnete Geheimnisse sind im Datenspeicher nicht zu unterscheiden. Dass
            ein Geheimnis geöffnet wurde, halten nur die Protokolle fest (siehe
            „Server-Log-Dateien“).
          </li>
        </ul>
        <p>
          Die Speicherung erfolgt auf Grundlage von Art. 6 Abs. 1 lit. b DSGVO. Sie ist
          erforderlich, um die vom Absender gewünschte einmalige Weitergabe des Geheimnisses
          auszuführen.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Benachrichtigung beim Abruf</h3>
        <p>
          Der Absender kann eine Benachrichtigung wünschen, sobald sein Geheimnis zum ersten Mal
          geöffnet wird. Dafür gibt er entweder eine Webhook-Adresse oder eine E-Mail-Adresse an,
          nie beides. Die Zieladresse ist personenbezogen, wenn sie eine Person erkennen lässt.
          Folgendes gilt dafür.
        </p>
        <h4 class="font-semibold text-text">Webhook</h4>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>
            Nur wenn der Absender eine Benachrichtigung wünscht: die von ihm eingegebene
            Webhook-Adresse, im Klartext, unter derselben Kennung und mit derselben Lebensdauer wie
            das Geheimnis. Der Server kann diese Adresse lesen. Sie kann personenbezogene Daten
            enthalten. Sie wird beim ersten Öffnen gelöscht, spätestens mit dem Ablauf.
          </li>
          <li>
            Beim ersten Öffnen sendet der Server genau eine Anfrage an diese Adresse, mit der
            Kennung des Links und dem Zeitpunkt des Öffnens, nie mit dem Geheimnis. Bei einem Fehler
            wiederholt er sie höchstens zweimal. Die Adresse wird nicht protokolliert.
          </li>
          <li>
            Der Empfänger der Anfrage ist der Betreiber des vom Absender gewählten Dienstes. Er
            sieht die Kennung, den Zeitpunkt und die Internetadresse, von der unser Server sendet.
          </li>
        </ul>
        <h4 class="font-semibold text-text">E-Mail</h4>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>
            Nur wenn der Betreiber einen Mailserver eingerichtet hat und der Absender eine
            Benachrichtigung per E-Mail wünscht: die von ihm eingegebene E-Mail-Adresse, im
            Klartext, unter derselben Kennung und mit derselben Lebensdauer wie das Geheimnis. Der
            Server kann diese Adresse lesen. Sie ist personenbezogen, und es kann die Adresse einer
            anderen Person als des Absenders sein. Sie wird beim ersten Öffnen gelöscht, spätestens
            mit dem Ablauf.
          </li>
          <li>
            Beim ersten Öffnen sendet der Server genau eine E-Mail mit festem Text an diese Adresse.
            Sie nennt die Kennung des Links und den Zeitpunkt des Öffnens, nie das Geheimnis, nie
            den Link und nichts über die Person, die es geöffnet hat. Bei einem Fehler wiederholt
            der Server den Versand höchstens zweimal.
          </li>
          <li>
            Die Mail läuft über den Mailserver des Betreibers, ausschließlich über eine
            verschlüsselte Verbindung. Dieser Mailserver und der Anbieter des Postfachs sehen die
            Adresse und die Mail. Die Adresse wird nicht protokolliert.
          </li>
          <li>
            Um den Versand zu begrenzen (höchstens drei Mails je Adresse und eine Höchstzahl je
            Stunde für den gesamten Dienst), zählt der Server im Datenspeicher des Dienstes (Redis
            oder Valkey), wie viele Mails eine Adresse in der laufenden Stunde erhielt. Er zählt
            unter einem Hashwert mit einem geheimen Schlüssel des Betreibers. Die Adresse steht dort
            nicht. Die Zähler werden nach höchstens einer Stunde gelöscht. Ist der Datenspeicher für
            die Zähler nicht erreichbar, sendet der Server keine Mail.
          </li>
        </ul>
        <p>
          Die Verarbeitung der Zieladresse erfolgt auf Grundlage von Art. 6 Abs. 1 lit. f DSGVO. Wir
          haben ein berechtigtes Interesse daran, die vom Absender gewünschte Benachrichtigung
          zuzustellen und dabei den Versand zu begrenzen, um Missbrauch zu verhindern. Die Adresse
          wird dafür nur kurz gespeichert und einmal verwendet.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Server-Log-Dateien</h3>
        <p>
          Bei jedem Aufruf dieser Website schreibt unsere Anwendung (unser Webserver) automatisch
          eine Protokollzeile, das Zugriffsprotokoll der Anwendung. Darin festgehalten werden:
        </p>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>Zeitpunkt der Anfrage</li>
          <li>
            IP-Adresse in voller Länge. Hinter dem vorgeschalteten Ingress ist das die Adresse, die
            dieser als Ihre meldet.
          </li>
          <li>
            eine zufällige, von unserem Server vergebene Anfrage-Kennung, mit der sich
            zusammengehörige Protokollzeilen einer einzelnen Anfrage zuordnen lassen
          </li>
          <li>Anfragemethode (z. B. GET)</li>
          <li>
            was angefragt wurde, als internes Muster: bei einem Seitenaufruf, welche Seite (z. B.
            „<code>/s/&#123;id&#125;</code>“ für den Link zu einem Geheimnis), bei einer Anfrage an
            die Schnittstelle deren Muster (z. B.
            „<code>/api/v1/secrets/&#123;id&#125;/open</code>“). Passt eine Anfrage zu keinem
            Muster, steht dort „unmatched“. In keinem Fall die vollständige aufgerufene Adresse,
            also nie die Kennung eines Links, und nie mit Parametern
          </li>
          <li>HTTP-Statuscode und übertragene Datenmenge</li>
          <li>Bearbeitungsdauer der Anfrage</li>
        </ul>
        <p>
          Nicht erfasst werden im Zugriffsprotokoll der Anwendung der Browsertyp Ihres Geräts
          (User-Agent) und eine etwaige Referrer-URL. Die Gesundheitsprüfungen des Betriebs
          (/healthz und /readyz) werden nicht protokolliert.
        </p>
        <p>
          Zusätzlich erhebt und speichert der vorgeschaltete Ingress (der Reverse-Proxy, über den
          Ihre Anfrage zu unserer Anwendung gelangt) automatisch Informationen in einem eigenen
          Zugriffsprotokoll, die Ihr Browser an uns übermittelt. Dies sind:
        </p>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>IP-Adresse</li>
          <li>Datum und Uhrzeit der Serveranfrage</li>
          <li>
            Anfragezeile (aufgerufene Seite bzw. Datei mit etwaigen Parametern, Anfragemethode und
            Protokollversion)
          </li>
          <li>HTTP-Statuscode und übertragene Datenmenge</li>
          <li>Browsertyp und Browserversion sowie verwendetes Betriebssystem (User-Agent)</li>
          <li>Referrer URL, sofern Ihr Browser sie übermittelt</li>
        </ul>
        <p>
          Die Anfragezeile enthält den Pfad. Das Protokoll des Ingress enthält deshalb die Kennung
          eines Links, wenn die Seite hinter dem Link geladen wird (<code>/s/&#123;id&#125;</code>)
          und wenn das Geheimnis geöffnet wird. Es hält damit fest, dass und wann eine Kennung
          abgerufen wurde, aber nie den Inhalt eines Geheimnisses. Den Schlüssel hinter dem Zeichen
          # sendet Ihr Browser nicht, er steht in keinem der beiden Protokolle.
        </p>
        <p>Eine Zusammenführung dieser Daten mit anderen Datenquellen wird nicht vorgenommen.</p>
        <p>
          Die Erfassung dieser Daten erfolgt auf Grundlage von Art. 6 Abs. 1 lit. f DSGVO. Der
          Websitebetreiber hat ein berechtigtes Interesse an der technisch fehlerfreien Darstellung,
          der Sicherheit und der Optimierung seiner Website sowie an der Abwehr von Missbrauch –
          hierzu müssen die Server-Log-Files erfasst werden. Wir verarbeiten die Log-Daten, um den
          Betrieb der Website sicherzustellen, Fehler zu analysieren und Missbrauch abzuwehren.
          Dieses Interesse haben wir gegen Ihre Rechte und Interessen abgewogen; die Daten werden
          auf das dafür Erforderliche beschränkt.
        </p>
        <p>
          Beide Log-Dateien, das Zugriffsprotokoll der Anwendung und das des Ingress, werden nur für
          einen begrenzten Zeitraum aufbewahrt und spätestens nach 30 Tagen automatisch gelöscht.
          Die einzige Ausnahme von diesen 30 Tagen: Log-Dateien, deren weitere Aufbewahrung zu
          Beweiszwecken erforderlich ist, sind bis zur endgültigen Klärung des jeweiligen Vorfalls
          von der Löschung ausgenommen.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Ratenbegrenzung</h3>
        <p>
          Um unseren Dienst vor Überlastung und Missbrauch zu schützen, begrenzen wir, wie viele
          Anfragen eine einzelne IP-Adresse innerhalb kurzer Zeit an die Schnittstelle für
          Geheimnisse stellen kann. Dazu zählt unser Server für jede Adresse, wie viele Anfragen
          kurz zuvor eingegangen sind; stellt eine Adresse zu viele Anfragen, werden weitere
          Anfragen von ihr kurzzeitig abgewiesen. Bei IPv6 zählt er je Netz, nach den ersten 64 Bit
          der Adresse.
        </p>
        <p>
          Dieser Zähler existiert ausschließlich im Arbeitsspeicher unseres Servers. Er wird nicht
          auf Festplatte geschrieben und nicht an Dritte übermittelt. Sobald eine Adresse eine Zeit
          lang keine weiteren Anfragen mehr stellt, verwirft unser Server den zugehörigen Zähler
          automatisch; eine darüberhinausgehende Aufbewahrung findet nicht statt.
        </p>
        <p>
          Diese Ratenbegrenzung gilt für das Anlegen eines Geheimnisses, das Prüfen, ob es noch
          vorhanden ist, und das Öffnen (Adressen unter <code>/api/v1/secrets</code>). Seitenaufrufe
          zählt sie nicht.
        </p>
        <p>
          Die Verarbeitung erfolgt auf Grundlage von Art. 6 Abs. 1 lit. f DSGVO. Wir haben ein
          berechtigtes Interesse daran, unseren Dienst vor Überlastung und missbräuchlichen
          Zugriffen zu schützen.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 id="umami" class="text-lg font-semibold text-text">Besucherstatistik mit Umami</h3>
        <p>
          Um zu verstehen, welche Inhalte unserer Website gelesen werden und wie Besucher zu uns
          finden, erstellen wir eine Besucherstatistik mit der Open-Source-Software Umami. Umami
          betreiben wir selbst auf eigener Hardware in Deutschland (siehe „Hosting auf eigener
          Hardware“). Unsere Website zählt Seitenaufrufe auf dem Server mit Umami; die Daten werden
          nicht an Dritte übermittelt.
        </p>
        <p>
          Umami läuft nicht in Ihrem Browser: Es wird kein Skript geladen, kein Cookie gesetzt und
          nichts auf Ihrem Endgerät gespeichert oder ausgelesen. Stattdessen meldet unser Webserver
          Aufrufe einer Seite an Umami, mit den Angaben, die Ihr Browser beim Aufruf ohnehin an uns
          übermittelt:
        </p>
        <ul class="flex list-disc flex-col gap-2 pl-6">
          <li>
            aufgerufene Seite als Routenmuster der Website, nicht als angefragter Pfad und ohne
            angehängte Parameter (ohne Seitentitel). Jeder Link zu einem Geheimnis ist der eine
            Eintrag <code>/s/&#123;id&#125;</code> und jeder Anfrage-Link der eine Eintrag
            <code>/r/&#123;id&#125;</code>, nie die Kennung
          </li>
          <li>
            Herkunft der Referrer URL (Protokoll, Domain und gegebenenfalls Port, ohne Pfad und
            Parameter), sofern Sie von einer anderen Website kommen und Ihr Browser sie übermittelt
          </li>
          <li>bevorzugte Sprache Ihres Browsers (die erste, die er anfragt)</li>
          <li>Browsertyp und Browserversion sowie verwendetes Betriebssystem (User-Agent)</li>
          <li>
            IP-Adresse, gekürzt auf das Netz /24 (IPv4) bzw. /48 (IPv6); die vollständige IP-Adresse
            erhält Umami nicht
          </li>
          <li>der Hostname dieser Website und die Kennung der Website bei Umami</li>
        </ul>
        <p>
          Aus der gekürzten IP-Adresse ermittelt Umami Land, Region und Stadt. Aus gekürzter
          IP-Adresse, User-Agent, einem geheimen Schlüssel und dem laufenden Monat bildet Umami eine
          pseudonyme Kennung, um die Seitenaufrufe eines Besuchs zusammenzufassen; die Kennung
          wechselt jeden Monat. Die IP-Adresse und den vollständigen User-Agent speichert Umami
          nicht, sondern nur die daraus abgeleiteten Angaben (Land, Region, Stadt, Browser,
          Betriebssystem) zusammen mit der pseudonymen Kennung. Eine Zusammenführung mit anderen
          Daten oder eine Identifizierung einzelner Besucher findet nicht statt.
        </p>
        <p>
          Gezählt wird, nachdem eine HTML-Seite erfolgreich ausgeliefert wurde (Statuscode 200). Der
          Link zu einem Geheimnis zählt als Seitenaufruf, sobald die Seite dahinter geladen wird,
          das Öffnen des Geheimnisses zählt nicht. Anfragen an die Schnittstelle
          (<code>/api</code>), Weiterleitungen, Fehlerseiten, die Gesundheits- und Metrik-Adressen
          und Dateien wie Skripte und Bilder werden nicht gezählt. Nicht erfasst werden außerdem
          Aufrufe, bei denen Ihr Browser das Signal „Do Not Track“ (DNT) oder „Global Privacy
          Control“ (GPC) sendet, Aufrufe, die Ihr Browser nur vorab lädt, Aufrufe, die Ihr Browser
          als etwas anderes als einen Seitenaufruf kennzeichnet (zum Beispiel Abrufe durch ein
          Skript oder in einem eingebetteten Rahmen), Aufrufe durch Bots und Anfragen aus privaten
          Adressbereichen.
        </p>
        <p>
          Die Statistikdaten werden nach 14 Monaten automatisch gelöscht. In den Sicherungskopien
          der Datenbank bleiben sie danach noch bis zu 15 Tage erhalten.
        </p>
        <p>
          Die Verarbeitung erfolgt auf Grundlage von Art. 6 Abs. 1 lit. f DSGVO. Wir haben ein
          berechtigtes Interesse daran, die Nutzung unserer Website statistisch auszuwerten, um
          unser Angebot zu verbessern, ohne dabei Daten unserer Besucher an Dritte weiterzugeben.
          Wir zählen, um zu verstehen, wie die Website genutzt wird. Dieses Interesse haben wir
          gegen Ihre Rechte und Interessen abgewogen; die Daten werden auf das dafür Erforderliche
          beschränkt. Sie können der Verarbeitung jederzeit widersprechen, indem Sie in Ihrem
          Browser „Do Not Track“ oder „Global Privacy Control“ aktivieren, oder indem Sie uns
          kontaktieren.
        </p>
      </div>

      <div class="flex flex-col gap-3">
        <h3 class="text-lg font-semibold text-text">Anfrage per E-Mail oder Telefon</h3>
        <p>
          Wenn Sie uns per E-Mail oder Telefon kontaktieren, wird Ihre Anfrage inklusive aller
          daraus hervorgehenden personenbezogenen Daten (Name, Telefonnummer, Anfrage) zum Zwecke
          der Bearbeitung Ihres Anliegens bei uns gespeichert und verarbeitet. Diese Daten geben wir
          nicht ohne Ihre Einwilligung weiter.
        </p>
        <p>
          Die Verarbeitung dieser Daten erfolgt auf Grundlage von Art. 6 Abs. 1 lit. b DSGVO, sofern
          Ihre Anfrage mit der Erfüllung eines Vertrags zusammenhängt oder zur Durchführung
          vorvertraglicher Maßnahmen erforderlich ist. In allen übrigen Fällen beruht die
          Verarbeitung auf unserem berechtigten Interesse an der effektiven Bearbeitung der an uns
          gerichteten Anfragen (Art. 6 Abs. 1 lit. f DSGVO) oder auf Ihrer Einwilligung (Art. 6 Abs.
          1 lit. a DSGVO) sofern diese abgefragt wurde; die Einwilligung ist jederzeit widerrufbar.
        </p>
        <p>
          Die von Ihnen an uns per Kontaktanfragen übersandten Daten verbleiben bei uns, bis Sie uns
          zur Löschung auffordern, Ihre Einwilligung zur Speicherung widerrufen oder der Zweck für
          die Datenspeicherung entfällt (z. B. nach abgeschlossener Bearbeitung Ihres Anliegens).
          Zwingende gesetzliche Bestimmungen – insbesondere gesetzliche Aufbewahrungsfristen –
          bleiben unberührt.
        </p>
        <p>
          Die Links zur Telefonnummer und zur E-Mail-Adresse öffnen die Telefon- bzw. Mailanwendung
          Ihres Geräts. Dabei werden von dieser Website keine Daten übermittelt.
        </p>
      </div>
    </section>
  </div>
</template>
