# KOPIC - Kubernetes Orchestrated Platform for IoT and Cloud

> ⚠️ **Note**: This repository contains the source code and resources developed as part of my **Bachelor’s Thesis**.  
> It is currently **not actively maintained**.

---

## 📖 Overview

The proposed architecture, called **KOPIC (Kubernetes Orchestrated Platform for IoT and Cloud)**, was designed to fully automate and standardize the lifecycle management of distributed workloads running on IoT devices.  

These workloads, defined as **experiments**, consist of groups of containers executed on nodes with constrained resources. The system aims to ensure:

- **Operational resilience**  
- **Scalability** with the number of devices  
- **Redundancy and fault-tolerance**  
- **Centralized observability** of distributed components  

Key goals of the project include:

- **Resource isolation** to separate different execution environments across cloud and edge  
- **Declarative model adoption** using high-level resources reconciled by controllers/operators  
- **Cloud-agnostic provisioning** to avoid dependency on a single provider  
- **Lightweight compatibility** with resource-constrained IoT devices  
- **Integrated monitoring and communication** for reliable distributed management  

---

## 🛠️ Features

- Crossplane controllers (**providers**) for dynamic resource provisioning  
- Declarative **Experiment** CRDs for testing workloads on IoT devices  
- **Istio integration** (e.g., WorkloadEntry) for service mesh and networking  
- **Prometheus resources** for monitoring and observability  
- **End-to-end tests** for cluster resources and controllers  

---

## 📂 Repository Structure
```
kopic/
├── cmd/                     # main entrypoints per i controller/operator
│   └── device-controller/   # esempio di controller specifico
│
├── pkg/                     # librerie riusabili (logica comune, util)
│
├── controllers/             # codice dei controller Crossplane (provider)
│   └── iotdevice_controller.go
│
├── config/                  # manifesti Kubernetes
│   ├── crd/                 # definizioni CRD personalizzate
│   ├── crossplane/          # risorse provider Crossplane
│   ├── istio/               # workloadEntry, virtualService, gateway...
│   ├── prometheus/          # ConfigMap, ServiceMonitor, rules
│   └── experiments/         # esperimenti di test (es. Experiment CRD)
│
├── deployments/             # Helm chart o kustomize overlay per deploy
│   ├── base/
│   └── overlays/            # es. dev, staging, prod
│
├── test/                    # test automatici
│   ├── integration/         # test su cluster (kind/k3s)
│   ├── e2e/                 # end-to-end con controller + risorse
│   └── resources/           # manifesti di test
│
├── docs/                    # documentazione (architettura, tesi, guide)
│   └── architecture.md
│
├── scripts/                 # script utili (setup cluster, cleanup, ecc.)
│
├── Makefile                 # comandi build, test, lint
├── go.mod / go.sum          # se il progetto è in Go
├── README.md                # descrizione del progetto
└── LICENSE
```

---

## 🚀 Getting Started

This project was built and tested on a **k3s cluster** with limited resources (Raspberry Pi).  
To experiment with KOPIC locally:

```bash
# Clone the repository
git clone https://github.com/<your-username>/kopic.git
cd kopic

# Apply base CRDs
kubectl apply -f config/crd/

# Deploy Crossplane resources
kubectl apply -f config/crossplane/

# Deploy Istio and Prometheus manifests as needed
kubectl apply -f config/istio/
kubectl apply -f config/prometheus/
```

⚠️ Disclaimer: This repository is for research and academic purposes only. It is not intended for production use.

📜 License

This project is licensed under the Apache License 2.0.
See the LICENSE

📚 Related Work

This repository is part of my Bachelor’s Thesis in Computer Science, focusing on Kubernetes for IoT and Edge Computing.
It explores lightweight orchestratio
