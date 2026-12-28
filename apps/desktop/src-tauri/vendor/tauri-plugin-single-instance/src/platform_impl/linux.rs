// Copyright 2019-2023 Tauri Programme within The Commons Conservancy
// SPDX-License-Identifier: Apache-2.0
// SPDX-License-Identifier: MIT

#[cfg(feature = "semver")]
use crate::semver_compat::semver_compat_string;

use crate::SingleInstanceCallback;
use tauri::{
    plugin::{self, TauriPlugin},
    AppHandle, Manager, RunEvent, Runtime,
};
use zbus::{
    block_on, connection::Builder, interface, names::WellKnownName, Connection, ObjectPath,
};

struct ConnectionHandle(Connection);

struct SingleInstanceDBus<R: Runtime> {
    callback: Box<SingleInstanceCallback<R>>,
    app_handle: AppHandle<R>,
}

#[interface(name = "org.SingleInstance.DBus")]
impl<R: Runtime> SingleInstanceDBus<R> {
    fn execute_callback(&mut self, argv: Vec<String>, cwd: String) {
        (self.callback)(&self.app_handle, argv, cwd);
    }
}

struct DBusName(String);

pub fn init<R: Runtime>(
    callback: Box<SingleInstanceCallback<R>>,
    dbus_id: Option<String>,
) -> TauriPlugin<R> {
    plugin::Builder::new("single-instance")
        .setup(move |app, _api| {
            let mut dbus_name = dbus_id.unwrap_or_else(|| app.config().identifier.clone());
            dbus_name.push_str(".SingleInstance");

            #[cfg(feature = "semver")]
            {
                dbus_name.push('_');
                dbus_name.push_str(semver_compat_string(&app.package_info().version).as_str());
            }

            let mut dbus_path = dbus_name.replace('.', "/").replace('-', "_");
            if !dbus_path.starts_with('/') {
                dbus_path = format!("/{dbus_path}");
            }

            let name = WellKnownName::try_from(dbus_name.as_str())?;
            let path = ObjectPath::try_from(dbus_path.as_str())?;
            let single_instance_dbus = SingleInstanceDBus {
                callback,
                app_handle: app.clone(),
            };

            // zbus keeps servicing the stored connection after setup returns.
            match block_on(
                Builder::session()
                    .name(&name)
                    .replace_existing_names(false)
                    .allow_name_replacements(false)
                    .serve_at(&path, single_instance_dbus)
                    .build(),
            ) {
                Ok(connection) => {
                    app.manage(ConnectionHandle(connection));
                }
                Err(zbus::Error::NameTaken) => {
                    let argv: Vec<_> = std::env::args_os()
                        .map(|arg| arg.to_string_lossy().into_owned())
                        .collect();
                    let cwd = std::env::current_dir().unwrap_or_default();
                    block_on(async {
                        Connection::session()
                            .await?
                            .call_method(
                                Some(&name),
                                &path,
                                Some("org.SingleInstance.DBus"),
                                "ExecuteCallback",
                                &(argv, cwd.to_string_lossy().as_ref()),
                            )
                            .await
                    })?;
                    app.cleanup_before_exit();
                    std::process::exit(0);
                }
                Err(error) => {
                    tracing::warn!("single-instance: session bus unavailable: {error}");
                }
            }

            app.manage(DBusName(dbus_name));

            Ok(())
        })
        .on_event(move |app, event| {
            if let RunEvent::Exit = event {
                destroy(app);
            }
        })
        .build()
}

pub fn destroy<R: Runtime, M: Manager<R>>(manager: &M) {
    if let Some(connection) = manager.try_state::<ConnectionHandle>() {
        if let Some(dbus_name) = manager
            .try_state::<DBusName>()
            .and_then(|name| WellKnownName::try_from(name.0.clone()).ok())
        {
            let _ = block_on(connection.0.release_name(dbus_name));
        }
    }
}
