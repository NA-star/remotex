use anyhow::{anyhow, Result};
use futures_util::{SinkExt, StreamExt};
use image::{codecs::jpeg::JpegEncoder, ImageBuffer, Rgba};
use serde::{Deserialize, Serialize};
use std::time::Duration;
use tokio_tungstenite::{connect_async, tungstenite::Message};
use windows::core::Interface;
use windows::Win32::Foundation::HMODULE;
use windows::Win32::Graphics::Direct3D::*;
use windows::Win32::Graphics::Direct3D11::*;
use windows::Win32::Graphics::Dxgi::*;
use windows::Win32::Graphics::Gdi::*;
use windows::Win32::UI::Input::KeyboardAndMouse::*;

#[derive(Serialize, Deserialize, Debug)]
struct Envelope {
    version: i32,
    #[serde(rename = "messageId")]
    message_id: String,
    #[serde(rename = "type")]
    msg_type: String,
    timestamp: String,
    payload: serde_json::Value,
}

#[tokio::main]
async fn main() -> Result<()> {
    println!("RemoteX Engine starting...");
    
    // 1. Test Input (Mouse move to center)
    unsafe {
        let hdc = GetDC(None);
        let w = GetDeviceCaps(hdc, HORZRES);
        let h = GetDeviceCaps(hdc, VERTRES);
        ReleaseDC(None, hdc);
        let inputs = [INPUT {
            r#type: INPUT_MOUSE,
            Anonymous: INPUT_0 {
                mi: MOUSEINPUT {
                    dx: w / 2, dy: h / 2, mouseData: 0,
                    dwFlags: MOUSEEVENTF_MOVE | MOUSEEVENTF_ABSOLUTE,
                    time: 0, dwExtraInfo: 0,
                },
            },
        }];
        SendInput(&inputs, std::mem::size_of::<INPUT>() as i32);
    }

    // 2. Connect to Go Signaling Server
    let token = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJlbWFpbCI6InRlc3RAZXhhbXBsZS5jb20iLCJ0eXAiOiJhY2Nlc3MiLCJpc3MiOiJyZW1vdGV4Iiwic3ViIjoiZTNmODgwOTAtOTBhZi00MzE3LWIxZjMtNmMzMDllNDU3YzJhIiwiYXVkIjpbInJlbW90ZXgtY2xpZW50cyJdLCJleHAiOjE3OTM2OTkwOTIsIm5iZiI6MTc5MzY5ODE5MiwiaWF0IjoxNzkzNjk4MTkyfQ.669zaSNakY_fKa2xy9xcNeQWSZDlzspashrQsPZu27k"; // <-- Yahan apna fresh token daalein
    let device_id = "RX-139627";
    let signal_url = format!("ws://127.0.0.1:8080/api/v1/signal?token={}&device_id={}", token, device_id);
    
    // FIX: Pass &str directly
    let (ws_signal, _) = connect_async(&signal_url).await?;
    let (mut write_signal, mut read_signal) = ws_signal.split();
    println!("✅ Connected to Signaling Server");

    let mut session_id = String::new();

    // 3. Wait for Session Request
    while let Some(msg) = read_signal.next().await {
        if let Ok(Message::Text(text)) = msg {
            if let Ok(env) = serde_json::from_str::<Envelope>(&text) {
                if env.msg_type == "session.request" {
                    session_id = env.payload["session_id"].as_str().unwrap_or("").to_string();
                    println!("⚠️ Session Requested! ID: {}", session_id);
                    
                    // Auto-Approve
                    let approve = serde_json::json!({
                        "version": 1, "messageId": uuid::Uuid::new_v4().to_string(),
                        "type": "session.approve", "timestamp": "2026-11-03T12:00:00Z",
                        "payload": { "session_id": session_id }
                    });
                    write_signal.send(Message::Text(approve.to_string())).await?;
                    break;
                }
            }
        }
    }

    // 4. Connect to Rust Relay and Stream Screen
    if !session_id.is_empty() {
        let relay_url = format!("ws://127.0.0.1:8081/relay?session_id={}&role=target", session_id);
        
        // FIX: Pass &str directly
        let (ws_relay, _) = connect_async(&relay_url).await?;
        let (mut write_relay, _) = ws_relay.split();
        println!("✅ Connected to Relay. Streaming screen...");

        // FIX: Initialize DXGI once, outside the loop!
        unsafe {
            let mut device = None; let mut context = None;
            D3D11CreateDevice(None, D3D_DRIVER_TYPE_HARDWARE, HMODULE::default(), D3D11_CREATE_DEVICE_BGRA_SUPPORT, None, D3D11_SDK_VERSION, Some(&mut device), None, Some(&mut context))?;
            let device = device.ok_or_else(|| anyhow!("Device creation failed"))?;
            let context = context.ok_or_else(|| anyhow!("Context creation failed"))?;
            let dxgi_device: IDXGIDevice = device.cast()?;
            let output = dxgi_device.GetAdapter()?.EnumOutputs(0)?;
            let duplication = output.cast::<IDXGIOutput1>()?.DuplicateOutput(&device)?;

            // Streaming Loop
            loop {
                if let Ok(jpeg_bytes) = capture_and_compress(&device, &context, &duplication) {
                    let _ = write_relay.send(Message::Binary(jpeg_bytes)).await;
                }
                // Use tokio sleep, not std thread sleep
                tokio::time::sleep(Duration::from_millis(100)).await; // ~10 FPS
            }
        }
    }

    Ok(())
}

// Helper function to capture DXGI and return JPEG bytes
unsafe fn capture_and_compress(
    device: &ID3D11Device,
    context: &ID3D11DeviceContext,
    duplication: &IDXGIOutputDuplication,
) -> Result<Vec<u8>> {
    let mut resource = None;
    let mut frame_info = DXGI_OUTDUPL_FRAME_INFO::default();
    
    // Try to acquire a frame
    if duplication.AcquireNextFrame(100, &mut frame_info, &mut resource).is_err() {
        return Err(anyhow!("Timeout acquiring frame"));
    }
    
    let resource = resource.ok_or_else(|| anyhow!("No frame resource"))?;
    let texture: ID3D11Texture2D = resource.cast()?;
    let mut desc = D3D11_TEXTURE2D_DESC::default();
    texture.GetDesc(&mut desc);

    // Staging
    let staging_desc = D3D11_TEXTURE2D_DESC { Usage: D3D11_USAGE_STAGING, BindFlags: 0, CPUAccessFlags: D3D11_CPU_ACCESS_READ.0 as u32, MiscFlags: 0, ..desc };
    let mut staging = None;
    device.CreateTexture2D(&staging_desc, None, Some(&mut staging))?;
    
    // FIX: Unwrap once and hold the value to avoid 'moved value' error
    let staging_tex = staging.ok_or_else(|| anyhow!("Staging creation failed"))?;
    
    context.CopyResource(&staging_tex, &texture);
    context.Flush();
    
    // We can release the frame now that it's copied to staging
    duplication.ReleaseFrame()?;

    // Map & Read
    let mut mapped = D3D11_MAPPED_SUBRESOURCE::default();
    context.Map(&staging_tex, 0, D3D11_MAP_READ, 0, Some(&mut mapped))?;
    let data = std::slice::from_raw_parts(mapped.pData as *const u8, (mapped.RowPitch * desc.Height) as usize);
    
    // Image encoding
    let mut img: ImageBuffer<Rgba<u8>, Vec<u8>> = ImageBuffer::new(desc.Width, desc.Height);
    for y in 0..desc.Height {
        for x in 0..desc.Width {
            let idx = (y * mapped.RowPitch + x * 4) as usize;
            let b = data[idx]; let g = data[idx+1]; let r = data[idx+2]; let a = data[idx+3];
            img.put_pixel(x, y, Rgba([r, g, b, a]));
        }
    }
    context.Unmap(&staging_tex, 0);

    // JPEG Compress
    let mut jpeg_bytes = Vec::new();
    let mut encoder = JpegEncoder::new_with_quality(&mut jpeg_bytes, 50); // 50% quality to save bandwidth
    encoder.encode_image(&img)?;
    
    Ok(jpeg_bytes)
}