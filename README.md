# 📀 DiscotecV3 | Professional Music Inventory Manager

> [!NOTE]
> 🇺🇸 **English version** | 🇮🇹 [**Versione Italiana in basso**](#-versione-italiana)

**DiscotecV3** is a high-end desktop application designed for the professional management of music inventories. It represents the third evolution of the project, rebuilt from scratch to offer superior performance, a fluid native interface, and centralized data management.

## 🏛️ System Architecture

The project moves away from a monolithic structure to a **Distributed Client-Server** model over the local area network (LAN):

- **Server Core:** Manages business logic, database transactions, and traffic routing to external APIs.
- **Desktop Client:** A rich and responsive interface designed for intensive, high-speed operations.
- **Parallelism:** The system is optimized to allow two desktop workstations to work concurrently on the same database without synchronization conflicts.

## ✨ Key Features

- **💻 Desktop Experience:** Native interface optimized for rapid workflows (keyboard shortcuts, mass data management).
- **🗄️ Relational Database:** Integration with **PostgreSQL** to guarantee data integrity and long-term persistence.
- **🌐 Discogs Bridge:** Integrated service for release search and automated management of sales listings on Discogs.
- **📡 LAN Sync:** Optimized communication protocol for real-time data exchange between clients and the local server.

## 🛠️ Technology Stack

- **Desktop Engine & Backend Core:** **Wails (Go)** - Ensures lightweight binaries and extremely low RAM/CPU usage. Perfect for cross-compiling from Fedora Linux to Windows 10.
- **Frontend UI:** **Svelte (TypeScript)** - Enables the creation of fluid, modern, and highly responsive interfaces even on older hardware.
- **Database:** PostgreSQL 15+
- **API:** Discogs REST API v2.0

---

## 📈 Roadmap & Code Quality

This version is not just an update, but a strict commitment to code quality:

- [ ] Implementation of a local caching system to speed up Discogs searches.
- [ ] Advanced conflict management for parallel sessions.
- [ ] PDF generation for sales reports and statistics.

<br>

---

# 🇮🇹 Versione Italiana

**DiscotecV3** è un'applicazione desktop di fascia alta progettata per la gestione professionale di inventari musicali. Rappresenta la terza evoluzione del progetto, ricostruita da zero per offrire prestazioni superiori, un'interfaccia nativa fluida e una gestione dei dati centralizzata.

## 🏛️ Architettura del Sistema

Il progetto abbandona la struttura monolitica per passare a un modello **Client-Server distribuito** su rete locale:

- **Server Core:** Gestisce la logica di business, le transazioni sul database e il traffico verso le API esterne.
- **Desktop Client:** Un'interfaccia ricca e reattiva pensata per l'operatività intensiva.
- **Parallelismo:** Il sistema è ottimizzato per permettere a due postazioni desktop di lavorare contemporaneamente sullo stesso database senza conflitti di sincronizzazione.

## ✨ Feature Principali

- **💻 Desktop Experience:** Interfaccia nativa ottimizzata per flussi di lavoro rapidi (scorciatoie da tastiera, gestione massiva dei dati).
- **🗄️ Database Relazionale:** Integrazione con **PostgreSQL** per garantire l'integrità dei dati e la persistenza a lungo termine.
- **🌐 Discogs Bridge:** Servizio integrato per la ricerca di release e la gestione automatizzata del listing di vendita su Discogs.
- **📡 LAN Sync:** Protocollo di comunicazione ottimizzato per lo scambio dati in tempo reale tra i client e il server locale.

## 🛠️ Stack Tecnologico

- **Motore Desktop & Backend Core:** **Wails (Go)** - Garantisce binari leggeri e consumi irrisori di RAM/CPU. Perfetto per la cross-compilazione da Fedora a Windows.
- **Frontend UI:** **Svelte (TypeScript)** - Permette la creazione di interfacce fluide, moderne e scattanti anche su hardware datato.
- **Database:** PostgreSQL 15+
- **API:** Discogs REST API v2.0

---

## 📈 Roadmap & Qualità

Questa versione non è solo un aggiornamento, ma un impegno verso la qualità del codice:

- [ ] Implementazione del sistema di caching locale per velocizzare la ricerca Discogs.
- [ ] Gestione avanzata dei conflitti per le sessioni parallele.
- [ ] Generazione di reportistica e statistiche di vendita in PDF.
