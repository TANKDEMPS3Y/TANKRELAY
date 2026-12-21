# Countries and SOCKS5 ports

Each country uses its fixed port from the Tor Automate reference. All
listeners bind to `127.0.0.1`; inactive countries do not listen.

| Country code | Country | SOCKS5 port |
|---|---|---:|
| DE | Germany | 9080 |
| TR | Turkey | 9081 |
| US | United States | 9082 |
| FR | France | 9083 |
| AT | Austria | 9084 |
| BE | Belgium | 9085 |
| RO | Romania | 9086 |
| CA | Canada | 9087 |
| SG | Singapore | 9088 |
| JP | Japan | 9089 |
| IE | Ireland | 9090 |
| FI | Finland | 9091 |
| ES | Spain | 9092 |
| PL | Poland | 9093 |
| NL | Netherlands | 9094 |
| IT | Italy | 9095 |
| CH | Switzerland | 9096 |
| SE | Sweden | 9097 |
| NO | Norway | 9098 |
| DK | Denmark | 9099 |
| IS | Iceland | 9100 |
| AU | Australia | 9101 |
| IN | India | 9102 |
| HK | Hong Kong | 9103 |
| UA | Ukraine | 9104 |
| CZ | Czechia | 9105 |
| KR | South Korea | 9106 |
| ZA | South Africa | 9107 |
| MX | Mexico | 9108 |
| MY | Malaysia | 9109 |
| AZ | Azerbaijan | 9110 |
| CY | Cyprus | 9111 |
| GR | Greece | 9112 |
| PT | Portugal | 9113 |
| HU | Hungary | 9114 |
| LU | Luxembourg | 9115 |
| GB | United Kingdom | 9116 |
| AR | Argentina | 9117 |
| TW | Taiwan | 9118 |
| BG | Bulgaria | 9119 |
| IL | Israel | 9120 |
| MD | Moldova | 9121 |
| RU | Russia | 9122 |
| CL | Chile | 9123 |
| CR | Costa Rica | 9124 |
| VN | Vietnam | 9125 |
| ID | Indonesia | 9126 |
| SC | Seychelles | 9127 |
| HR | Croatia | 9128 |
| TN | Tunisia | 9129 |

## Enable and disable

```sh
sudo tankrelay enable DE
sudo tankrelay enable germany
sudo tankrelay disable DE
sudo tankrelay disable all
```

Country state survives service restart. The manager starts one controller and
one retry supervisor for each enabled country. Startup failure in one country
does not cancel the other country supervisors.

The port opens only after Core can obtain a usable account pass and initialize
that country's controller. An enabled selection by itself does not prove
that a listener or upstream route is ready.

The menu's SOCKS5 test checks the country listener and then sends an HTTPS
request through it to `ipinfo.io`. Success reports the observed exit IP and
country. This tests actual egress for the selected listener; it does not prove
that every destination or service will use the same route.

## Security boundary

No country listener binds to a public interface. `127.0.0.1` is enforced in
the Go listener construction. SOCKS5 username/password authentication is
applied when configured.
