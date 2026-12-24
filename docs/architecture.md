# Architecture

## Trust zones

```mermaid
flowchart LR
  subgraph net["Untrusted zone: network"]
    A["attacker or scanner"]
  end
  subgraph pot["Exposed zone: isolated host"]
    G["gopot<br/>FTP, Telnet, HTTP"] --> L[("events.jsonl<br/>attacker-controlled data")]
  end
  subgraph ana["Trusted zone: analyst"]
    R["log review"]
  end
  A -->|hostile input| G
  G -->|fake responses| A
  L -->|separate admin channel| R
```

Everything received from the network is hostile, including what ends up in the log.
Treat log fields as data: never execute them, open captured paths or reuse captured passwords.

gopot bounds connections, session time, input size and log size. It never executes
received commands and never grants access. It does not isolate the host or filter
outbound traffic: that is the operator's job. It does not transfer logs either.
