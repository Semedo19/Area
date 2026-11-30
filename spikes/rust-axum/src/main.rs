use std::env::{self, VarError};
use std::error::Error;
use std::net::{Ipv4Addr, SocketAddr};

use axum::{Json, Router, routing::get};
use axum::extract::State;
use serde_json::{Value, json};
use tokio::net::TcpListener;

const DEFAULT_PORT: u16 = 8000;

#[derive(Clone)]
struct AppState {
    port: u16,
}

async fn ping(State(state): State<AppState>) -> Json<Value> {
    Json(json!({ "status": "ok", "port": state.port }))
}

async fn hello_world() -> &'static str {
    "Hello World!"
}

fn read_port() -> Result<u16, Box<dyn Error>> {
    match env::var("PORT") {
        Ok(raw) => raw
            .parse()
            .map_err(|err| format!("invalid PORT {raw:?}: {err}").into()),
        Err(VarError::NotPresent) => Ok(DEFAULT_PORT),
        Err(err) => Err(err.into()),
    }
}

#[tokio::main]
async fn main() -> Result<(), Box<dyn Error>> {
    let port = read_port()?;

    let router = Router::new()
        .route("/ping", get(ping))
        .route("/", get(hello_world))
        .with_state(AppState { port });

    let addr = SocketAddr::from((Ipv4Addr::UNSPECIFIED, port));
    let listener = TcpListener::bind(addr).await?;
    println!("listening on {addr}");

    axum::serve(listener, router).await?;
    Ok(())
}
