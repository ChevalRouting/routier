import type { ReactNode } from "react";
import Link from "@docusaurus/Link";
import useBaseUrl from "@docusaurus/useBaseUrl";
import useDocusaurusContext from "@docusaurus/useDocusaurusContext";
import Layout from "@theme/Layout";
import CodeBlock from "@theme/CodeBlock";

import dashboard from "../../../docs/screenshots/routier-desktop-dashboard.png";
import reports from "../../../docs/screenshots/routier-desktop-reports.png";
import topology from "../../../docs/screenshots/routier-desktop-topology.png";
import phoneDashboard from "../../../docs/screenshots/routier-phone-dashboard.png";
import phoneInterfaces from "../../../docs/screenshots/routier-phone-interfaces.png";
import phoneDiff from "../../../docs/screenshots/routier-phone-diff.png";
import styles from "./index.module.css";

type Card = {
	title: string;
	body: string;
};

type Shot = {
	src: string;
	alt: string;
	caption: string;
};

type TryPath = {
	title: string;
	body: string;
	to: string;
	action: string;
	code?: (repoUrl: string) => string;
};

const audiences: Card[] = [
	{
		title: "Home and homelab",
		body: "A guided setup on first sign-in covers the Internet uplink and local networks, then every section stays one page away.",
	},
	{
		title: "Small offices and branch sites",
		body: "WireGuard between sites, a DHCP and DNS server, a stateful firewall and two-router failover, managed from a browser or a phone.",
	},
	{
		title: "Network engineers",
		body: "BGP, OSPF and BFD through FRR, VRFs, policy routing, sFlow export, managed switches, and every change available as YAML, CLI and API.",
	},
];

const features: Card[] = [
	{
		title: "One declarative config",
		body: "Interfaces, routing, firewall and services live in a single YAML document. Routier renders it and applies only what changed.",
	},
	{
		title: "Rollback on every change",
		body: "Each apply takes a snapshot and arms a watchdog. If you lose access and do not confirm, the previous state comes back in 60 seconds.",
	},
	{
		title: "Web UI, API and CLI",
		body: "A responsive web UI and an HTTP API sit on the same engine as the routier command, so every action has three ways in.",
	},
	{
		title: "Full networking stack",
		body: "VLANs, bridges, bonds, VRFs, static and dynamic routing, WireGuard, Kea DHCP, BIND DNS and an nftables firewall.",
	},
	{
		title: "High availability",
		body: "Two routers share virtual addresses with VRRP and replicate connection state with conntrackd, so failover keeps sessions alive.",
	},
	{
		title: "Built on plain Alpine",
		body: "Install from an ISO, a cloud image or a signed apk package. Updates arrive through the same package manager as the rest of the system.",
	},
];

const tryPaths: TryPath[] = [
	{
		title: "In a virtual machine",
		body: "Boot the ISO with two network adapters, open the web UI and follow the setup. Your own network stays untouched.",
		to: "/docs/quickstart",
		action: "Try it",
	},
	{
		title: "On a cloud provider",
		body: "Build the qcow2 cloud image with task cloud and pass a password and a config through cloud-init user-data.",
		to: "/docs/installation#cloud-images",
		action: "Build the cloud image",
	},
	{
		title: "On an Alpine Linux box",
		body: "Add the signed repository and install the package. Networking is left alone until you apply and confirm.",
		to: "/docs/installation#package-install",
		action: "Install the package",
		code: (repoUrl: string) => `setup-apkrepos -c -1
wget -qO /etc/apk/keys/routier.rsa.pub ${repoUrl}/routier.rsa.pub
echo ${repoUrl}/v$(cut -d. -f1,2 /etc/alpine-release)/nightly >> /etc/apk/repositories
apk update && apk add routier`,
	},
];

const desktopShots: Shot[] = [
	{
		src: topology,
		alt: "The network topology with routes, BGP neighbors, VRFs and WireGuard tunnels",
		caption: "Network topology",
	},
	{
		src: reports,
		alt: "Traffic reports with top talkers and protocols",
		caption: "Traffic reports",
	},
];

const phoneShots: Shot[] = [
	{
		src: phoneDashboard,
		alt: "The dashboard on a phone",
		caption: "Dashboard",
	},
	{
		src: phoneInterfaces,
		alt: "The interface list on a phone",
		caption: "Interfaces",
	},
	{
		src: phoneDiff,
		alt: "The pending change review on a phone",
		caption: "Review a change",
	},
];

const exampleConfig = `version: v5.0.0

hostname: router

interfaces:
  wan:
    select: eth[0]
    addresses: [dhcp]
  lan:
    select: eth[1]
    addresses: [192.168.1.1/24]

dhcp:
  enabled: true
  subnets4:
    - subnet: 192.168.1.0/24
      interface: lan
      pools:
        - 192.168.1.100-192.168.1.200
      gateway: 192.168.1.1
      dns: [192.168.1.1]

nftables:
  chains:
    input:
      policy: drop
      rules: |
        iifname lo accept
        ct state established,related accept
        ct state invalid drop
        meta l4proto { icmp, icmpv6 } accept
        iifname $lan_interfaces tcp dport { 22, 8080 } accept
        iifname $lan_interfaces udp dport 67 accept
    forward:
      policy: drop
      rules: |
        ct state established,related accept
        iifname $lan_interfaces oifname $wan_interfaces accept
    postrouting:
      rules: |
        oifname $wan_interfaces masquerade

dns:
  nameservers: [127.0.0.1]
  server:
    enabled: true
    listen: [127.0.0.1, iface(lan)]
    allow_from: [127.0.0.1/32, 192.168.1.0/24]
    allow_inbound: [lan]
    upstreams: [1.1.1.1, 9.9.9.9]
`;

function useSiteUrls(): { repoUrl: string; githubUrl: string } {
	const { siteConfig } = useDocusaurusContext();
	return siteConfig.customFields as { repoUrl: string; githubUrl: string };
}

function Hero(): ReactNode {
	const { siteConfig } = useDocusaurusContext();
	const { githubUrl } = useSiteUrls();
	const logo = useBaseUrl("/img/logo.svg");
	return (
		<header className={styles.hero}>
			<div className={styles.wrap}>
				<div className={styles.logo}>
					<img src={logo} alt="" />
				</div>
				<h1 className={styles.title}>{siteConfig.title}</h1>
				<p className={styles.tagline}>
					A router and firewall for Alpine Linux, configured from one YAML
					file, a web UI or an API, with a rollback safety net on every change.
				</p>
				<p className={styles.motto}>
					{"Déjà vu, I've just been in this state before."}
				</p>
				<div className={styles.actions}>
					<Link className={styles.button} to="/docs/quickstart">
						Try it
					</Link>
					<Link
						className={`${styles.button} ${styles.buttonSecondary}`}
						to="/docs/"
					>
						Read the docs
					</Link>
				</div>
				<p className={styles.meta}>
					Free and open source, MIT licensed · <Link href={githubUrl}>GitHub</Link>{" "}
					· <Link to="/docs/installation">Installation</Link>
				</p>
			</div>
		</header>
	);
}

function Figure({ shot, className }: { shot: Shot; className?: string }): ReactNode {
	return (
		<figure className={`${styles.shot} ${className ?? ""}`}>
			<img src={shot.src} alt={shot.alt} loading="lazy" />
			<figcaption>{shot.caption}</figcaption>
		</figure>
	);
}

function Cards({ items }: { items: Card[] }): ReactNode {
	return (
		<div className={styles.cards}>
			{items.map((item) => (
				<div className={styles.card} key={item.title}>
					<h3>{item.title}</h3>
					<p>{item.body}</p>
				</div>
			))}
		</div>
	);
}

function Showcase(): ReactNode {
	return (
		<section className={styles.section}>
			<figure className={styles.shot}>
				<img
					src={dashboard}
					alt="The Routier dashboard with interface status, resource usage and traffic charts"
				/>
			</figure>
		</section>
	);
}

function Features(): ReactNode {
	return (
		<section className={styles.section}>
			<Cards items={features} />
		</section>
	);
}

function Audiences(): ReactNode {
	return (
		<section className={styles.section}>
			<h2>Who it is for</h2>
			<p className={styles.lead}>
				From a home network to a fleet of branch routers, on the same engine.
			</p>
			<Cards items={audiences} />
		</section>
	);
}

function TryIt(): ReactNode {
	const { repoUrl } = useSiteUrls();
	return (
		<section className={styles.section}>
			<h2>Three ways to try it</h2>
			<p className={styles.lead}>
				Networking is left alone until you apply a change and confirm it.
			</p>
			<div className={styles.cards}>
				{tryPaths.map((path) => (
					<div className={`${styles.card} ${styles.tryCard}`} key={path.title}>
						<h3>{path.title}</h3>
						<p>{path.body}</p>
						{path.code && (
							<CodeBlock language="bash" className={styles.tryCode}>
								{path.code(repoUrl)}
							</CodeBlock>
						)}
						<Link className={styles.tryLink} to={path.to}>
							{path.action} →
						</Link>
					</div>
				))}
			</div>
		</section>
	);
}

function Example(): ReactNode {
	return (
		<section className={styles.section}>
			<h2>A whole router, in one file</h2>
			<p className={styles.lead}>
				The web UI writes the same document you can edit by hand. Run{" "}
				<code>routier plan</code> to see what changes and{" "}
				<code>routier apply</code> to apply it.{" "}
				<Link to="/docs/configuration">See the configuration model →</Link>
			</p>
			<CodeBlock language="yaml" title="/etc/routier/config.yml">
				{exampleConfig}
			</CodeBlock>
		</section>
	);
}

function Screens(): ReactNode {
	return (
		<section className={styles.section}>
			<h2>Routing and traffic</h2>
			<p className={styles.lead}>
				See how traffic leaves the router and where it goes, live and over time.
			</p>
			<div className={styles.grid}>
				{desktopShots.map((shot) => (
					<Figure shot={shot} key={shot.caption} />
				))}
			</div>
			<div className={styles.phone}>
				<div className={styles.phoneText}>
					<h2>Designed for your phone</h2>
					<p className={styles.lead}>
						The web UI is built for small screens first, not shrunk to fit
						them: large touch targets, settings in bottom sheets, and a full
						diff to review before every change. Add it to your home screen
						and manage the router from anywhere.
					</p>
				</div>
				<div className={styles.phoneShots}>
					{phoneShots.map((shot) => (
						<Figure shot={shot} className={styles.phoneShot} key={shot.caption} />
					))}
				</div>
			</div>
		</section>
	);
}

function HelpTest(): ReactNode {
	const { githubUrl } = useSiteUrls();
	return (
		<section className={styles.section}>
			<div className={styles.callout}>
				<h2>Help shape Routier</h2>
				<p className={styles.lead}>
					Routier is young and moves quickly. Reports from hardware, networks
					and workflows we do not have are the most useful contribution right
					now, whether it is a crash or a label that did not make sense.
				</p>
				<div className={styles.actions}>
					<Link className={styles.button} href={`${githubUrl}/issues/new/choose`}>
						Report an issue
					</Link>
					<Link
						className={`${styles.button} ${styles.buttonSecondary}`}
						to="/docs/help-test"
					>
						How to help test
					</Link>
				</div>
			</div>
		</section>
	);
}

export default function Home(): ReactNode {
	const { siteConfig } = useDocusaurusContext();
	return (
		<Layout title={siteConfig.title} description={siteConfig.tagline}>
			<div className={styles.page}>
				<Hero />
				<main className={styles.wrap}>
					<Showcase />
					<Features />
					<Audiences />
					<TryIt />
					<Example />
					<Screens />
					<HelpTest />
				</main>
			</div>
		</Layout>
	);
}
