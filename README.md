# Go-Service-Probe

A lightweight, zero-dependency AIOps Agent and Service Probe written in pure Go.

## Overview
Go-Service-Probe is an AI-driven infrastructure inspection tool. It implements a native ReAct (Reason + Act) engine to parse natural language commands, dynamically execute infrastructure probes (e.g., HTTP stress testing, health checks), and synthesize diagnostic reports using LLM APIs.

## Features
- **Pure Go ReAct Engine**: No heavy frameworks (LangChain/Eino). Implements OpenAI's standard Function Calling protocol natively.
- **Generic HTTP Stress Tool**: A Goroutine-based concurrency engine for load testing any API endpoint.
- **Decoupled Architecture**: Tools are abstracted via standard Go interfaces, making it easy to plug in new inspection capabilities (e.g., Redis/RabbitMQ checks).

## Getting Started

1. Clone the repository:
   ```bash
   git clone [https://github.com/stywzn/Go-Service-Probe.git](https://github.com/stywzn/Go-Service-Probe.git)