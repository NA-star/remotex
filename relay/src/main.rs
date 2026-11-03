use axum::{
    extract::{
        ws::{Message, WebSocket, WebSocketUpgrade},
        Query, State,
    },
    response::IntoResponse,
    routing::get,
    Router,
};
use futures::{sink::SinkExt, stream::StreamExt};
use serde::Deserialize;
use std::{collections::HashMap, net::SocketAddr, sync::Arc};
use tokio::sync::{mpsc, Mutex};
use tracing::{info, warn};

// --- Models ---

#[derive(Deserialize)]
struct RelayParams {
    session_id: String,
    role: String, // "operator" or "target"
}

type Tx = mpsc::UnboundedSender<Message>;

// The RelayState holds active sessions. 
// Each session can have an operator and a target.
#[derive(Default)]
struct RelayState {
    // session_id -> (operator_tx, target_tx)
    sessions: HashMap<String, (Option<Tx>, Option<Tx>)>,
}

type SharedState = Arc<Mutex<RelayState>>;

// --- Main Server ---

#[tokio::main]
async fn main() {
    tracing_subscriber::fmt::init();

    let state: SharedState = Arc::new(Mutex::new(RelayState::default()));

    let app = Router::new()
        .route("/relay", get(ws_handler))
        .with_state(state);

    let addr = SocketAddr::from(([127, 0, 0, 1], 8081));
    info!("Relay listening on {}", addr);

    let listener = tokio::net::TcpListener::bind(addr).await.unwrap();
    axum::serve(listener, app).await.unwrap();
}

// --- WebSocket Handler ---

async fn ws_handler(
    ws: WebSocketUpgrade,
    Query(params): Query<RelayParams>,
    State(state): State<SharedState>,
) -> impl IntoResponse {
    info!("Incoming connection: session={}, role={}", params.session_id, params.role);
    ws.on_upgrade(move |socket| handle_socket(socket, params, state))
}

async fn handle_socket(socket: WebSocket, params: RelayParams, state: SharedState) {
    let (mut ws_sender, mut ws_receiver) = socket.split();
    let (tx, mut rx) = mpsc::unbounded_channel::<Message>();

    // Register this connection in the state
    {
        let mut st = state.lock().await;
        let session = st.sessions.entry(params.session_id.clone()).or_insert((None, None));
        
        if params.role == "operator" {
            if session.0.is_some() {
                warn!("Operator already connected for session {}", params.session_id);
                return;
            }
            session.0 = Some(tx.clone());
        } else if params.role == "target" {
            if session.1.is_some() {
                warn!("Target already connected for session {}", params.session_id);
                return;
            }
            session.1 = Some(tx.clone());
        } else {
            warn!("Invalid role: {}", params.role);
            return;
        }
    }

    // Spawn a task to forward messages from the channel to the WebSocket
    let send_task = tokio::spawn(async move {
        while let Some(msg) = rx.recv().await {
            if ws_sender.send(msg).await.is_err() {
                break;
            }
        }
    });

    // Read messages from the WebSocket and route them to the peer
    while let Some(Ok(msg)) = ws_receiver.next().await {
        // We only forward binary and text messages
        if matches!(&msg, Message::Text(_) | Message::Binary(_)) {
            let st = state.lock().await;
            if let Some((op_tx, tg_tx)) = st.sessions.get(&params.session_id) {
                let peer_tx = if params.role == "operator" { tg_tx } else { op_tx };
                
                if let Some(peer) = peer_tx {
                    // Send the message to the peer
                    let _ = peer.send(msg);
                }
            }
        }
    }

    // Cleanup on disconnect
    {
        let mut st = state.lock().await;
        if let Some(session) = st.sessions.get_mut(&params.session_id) {
            if params.role == "operator" {
                session.0 = None;
            } else {
                session.1 = None;
            }
            if session.0.is_none() && session.1.is_none() {
                st.sessions.remove(&params.session_id);
            }
        }
    }
    
    send_task.abort();
    info!("Disconnected: session={}, role={}", params.session_id, params.role);
}