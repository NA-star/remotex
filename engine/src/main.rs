use anyhow::{anyhow, Result};
use std::thread;
use std::time::Duration;
use windows::core::Interface;
use windows::Win32::Foundation::HMODULE; // <--- Added this
use windows::Win32::Graphics::Direct3D::*;
use windows::Win32::Graphics::Direct3D11::*;
use windows::Win32::Graphics::Dxgi::*;
use windows::Win32::Graphics::Gdi::*;
use windows::Win32::UI::Input::KeyboardAndMouse::*;

fn main() -> Result<()> {
    println!("RemoteX Engine started.");

    // 1. Get screen dimensions
    let (width, height) = unsafe {
        let hdc = GetDC(None);
        let w = GetDeviceCaps(hdc, HORZRES);
        let h = GetDeviceCaps(hdc, VERTRES);
        ReleaseDC(None, hdc);
        (w, h)
    };
    println!("Primary Screen Resolution: {}x{}", width, height);

    // 2. Test Input Injection (Mouse to center)
    println!("Moving mouse to center of screen...");
    unsafe {
        let inputs = [INPUT {
            r#type: INPUT_MOUSE,
            Anonymous: INPUT_0 {
                mi: MOUSEINPUT {
                    dx: width / 2,
                    dy: height / 2,
                    mouseData: 0,
                    dwFlags: MOUSEEVENTF_MOVE | MOUSEEVENTF_ABSOLUTE,
                    time: 0,
                    dwExtraInfo: 0,
                },
            },
        }];
        if SendInput(&inputs, std::mem::size_of::<INPUT>() as i32) > 0 {
            println!("✅ Mouse moved successfully!");
        }
    }

    // 3. Test DXGI Screen Capture
    println!("Initializing DXGI Desktop Duplication...");
    unsafe { capture_screen_hash()?; }

    thread::sleep(Duration::from_secs(1));
    println!("Engine exiting.");
    Ok(())
}

unsafe fn capture_screen_hash() -> Result<()> {
    let mut device = None;
    let mut context = None;
    D3D11CreateDevice(
        None,
        D3D_DRIVER_TYPE_HARDWARE,
        HMODULE::default(),
        D3D11_CREATE_DEVICE_BGRA_SUPPORT,
        None,
        D3D11_SDK_VERSION,
        Some(&mut device),
        None,
        Some(&mut context),
    )?;
    let device = device.ok_or_else(|| anyhow!("Failed to create D3D11 device"))?;
    let context = context.ok_or_else(|| anyhow!("Failed to create D3D11 context"))?;

    let dxgi_device: IDXGIDevice = device.cast()?;
    let adapter = dxgi_device.GetAdapter()?;
    let output = adapter.EnumOutputs(0)?;
    let output1: IDXGIOutput1 = output.cast()?;
    let duplication = output1.DuplicateOutput(&device)?;

    println!("Acquiring frame...");
    
    let mut resource = None;
    let mut frame_info = DXGI_OUTDUPL_FRAME_INFO::default();
    let mut acquired = false;

    for _ in 0..20 {
        if duplication.AcquireNextFrame(100, &mut frame_info, &mut resource).is_ok() {
            if frame_info.AccumulatedFrames > 0 && resource.is_some() {
                acquired = true;
                break;
            }
            duplication.ReleaseFrame()?;
            resource = None;
        }
        thread::sleep(Duration::from_millis(50));
    }

    if !acquired {
        return Err(anyhow!("Failed to acquire actual frame."));
    }

    let res = resource.unwrap();
    let texture: ID3D11Texture2D = res.cast()?;
    let mut desc = D3D11_TEXTURE2D_DESC::default();
    texture.GetDesc(&mut desc);

    let staging_desc = D3D11_TEXTURE2D_DESC {
        Usage: D3D11_USAGE_STAGING,
        BindFlags: 0,
        CPUAccessFlags: D3D11_CPU_ACCESS_READ.0 as u32,
        MiscFlags: 0,
        ..desc
    };
    let mut staging_texture = None;
    device.CreateTexture2D(&staging_desc, None, Some(&mut staging_texture))?;
    let staging_texture = staging_texture.ok_or_else(|| anyhow!("Failed to create staging texture"))?;

    // FIX: Copy the resource to staging BEFORE releasing the frame!
    context.CopyResource(&staging_texture, &texture);
    context.Flush();

    // Now it is safe to release the frame
    duplication.ReleaseFrame()?;

    let mut mapped = D3D11_MAPPED_SUBRESOURCE::default();
    context.Map(&staging_texture, 0, D3D11_MAP_READ, 0, Some(&mut mapped))?;

    let data_ptr = mapped.pData as *const u8;
    let mut hash: u64 = 0;

    // Read the center pixel
    let center_x = (desc.Width / 2) as usize;
    let center_y = (desc.Height / 2) as usize;
    let offset = (center_y * mapped.RowPitch as usize) + (center_x * 4);
    
    let b = *data_ptr.add(offset);
    let g = *data_ptr.add(offset + 1);
    let r = *data_ptr.add(offset + 2);
    let a = *data_ptr.add(offset + 3);

    // Hash the middle row
    let row_start = center_y * mapped.RowPitch as usize;
    for i in 0..(desc.Width as usize * 4) {
        hash = hash.wrapping_add(*data_ptr.add(row_start + i) as u64);
    }

    context.Unmap(&staging_texture, 0);

    println!("✅ Captured actual frame!");
    println!("Resolution: {}x{}", desc.Width, desc.Height);
    println!("Center Pixel (BGRA): {}, {}, {}, {}", b, g, r, a);
    println!("Middle Row Checksum: {}", hash);

    Ok(())
}