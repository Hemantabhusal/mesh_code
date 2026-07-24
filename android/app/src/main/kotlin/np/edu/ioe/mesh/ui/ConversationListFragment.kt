package np.edu.ioe.mesh.ui

import android.app.AlertDialog
import android.content.ContentValues
import android.content.Context
import android.graphics.BitmapFactory
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.provider.MediaStore
import android.view.LayoutInflater
import android.view.View
import android.view.ViewGroup
import android.widget.*
import androidx.activity.result.contract.ActivityResultContracts
import androidx.fragment.app.Fragment
import androidx.recyclerview.widget.LinearLayoutManager
import androidx.recyclerview.widget.RecyclerView
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import kotlinx.coroutines.*
import np.edu.ioe.mesh.R
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.text.SimpleDateFormat
import java.util.Locale

class ConversationListFragment : Fragment() {

    private lateinit var contactList: RecyclerView
    private lateinit var identityLabel: TextView
    private lateinit var statusLabel: TextView
    private lateinit var connectButton: Button
    private lateinit var addContactButton: Button
    private lateinit var myQrButton: Button
    private lateinit var progressBar: ProgressBar
    private lateinit var emptyHint: TextView
    private lateinit var wifiIndicator: ImageView
    private var connected = false
    private var autoSyncJob: Job? = null
    private var syncJob: Job? = null

    private val qrScannerLauncher = registerForActivityResult(ScanContract()) { result ->
        if (result.contents != null) {
            importContactFromQrText(result.contents)
        }
    }

    private val pickImageLauncher = registerForActivityResult(
        ActivityResultContracts.GetContent()
    ) { uri: Uri? ->
        uri?.let { importContactFromUri(it) }
    }

    override fun onCreateView(
        inflater: LayoutInflater, container: ViewGroup?, savedInstanceState: Bundle?
    ): View {
        val view = inflater.inflate(R.layout.fragment_conversation_list, container, false)
        contactList = view.findViewById(R.id.contact_list)
        identityLabel = view.findViewById(R.id.identity_label)
        statusLabel = view.findViewById(R.id.connection_status)
        connectButton = view.findViewById(R.id.connect_button)
        addContactButton = view.findViewById(R.id.add_contact_button)
        myQrButton = view.findViewById(R.id.my_qr_button)
        progressBar = view.findViewById(R.id.connection_progress)
        emptyHint = view.findViewById(R.id.empty_contacts_hint)
        wifiIndicator = view.findViewById(R.id.wifi_indicator)
        contactList.layoutManager = LinearLayoutManager(requireContext())
        identityLabel.text = try { "ID: ${mobile.Mobile.myIdentity()}" } catch (_: Exception) { "ID: —" }
        connectButton.setOnClickListener { connectToNode() }
        addContactButton.setOnClickListener { showAddContactOptions() }
        myQrButton.setOnClickListener { showMyQr() }
        updateWifiIndicator()
        loadContacts()
        return view
    }

    override fun onResume() {
        super.onResume()
        updateWifiIndicator()
        if (connected) startAutoSync()
    }

    override fun onPause() {
        super.onPause()
        autoSyncJob?.cancel()
        syncJob?.cancel()
    }

    private fun updateWifiIndicator() {
        val cm = requireContext().getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return
        val cap = cm.getNetworkCapabilities(cm.activeNetwork)
        val hasWifi = cap?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true
        wifiIndicator.setImageResource(
            if (hasWifi) android.R.drawable.presence_online else android.R.drawable.presence_offline
        )
        wifiIndicator.visibility = View.VISIBLE
    }

    private fun showAddContactOptions() {
        val options = arrayOf("Scan QR code", "Pick from gallery")
        AlertDialog.Builder(requireContext())
            .setTitle("Add Contact")
            .setItems(options) { _, which ->
                when (which) {
                    0 -> startQrScanner()
                    1 -> pickImageLauncher.launch("image/*")
                }
            }
            .show()
    }

    private fun startQrScanner() {
        val scanOptions = ScanOptions().apply {
            setDesiredBarcodeFormats(ScanOptions.QR_CODE)
            setPrompt("Point the camera at a QR contact code")
            setBeepEnabled(false)
        }
        qrScannerLauncher.launch(scanOptions)
    }

    private fun importContactFromQrText(qrText: String) {
        val nameInput = EditText(requireContext()).apply {
            hint = "Contact name"
            inputType = android.text.InputType.TYPE_CLASS_TEXT or android.text.InputType.TYPE_TEXT_VARIATION_PERSON_NAME
            maxLines = 1
        }
        AlertDialog.Builder(requireContext())
            .setTitle("Add Contact")
            .setMessage("QR code scanned. Enter a name.")
            .setView(nameInput)
            .setPositiveButton("Import") { _, _ ->
                val name = nameInput.text.toString().trim()
                if (name.isEmpty()) {
                    Toast.makeText(requireContext(), "Name is required", Toast.LENGTH_SHORT).show()
                    return@setPositiveButton
                }
                CoroutineScope(Dispatchers.Main).launch {
                    try {
                        File(requireContext().cacheDir, "scanned-contact.json").writeText(qrText)
                        withContext(Dispatchers.Default) {
                            mobile.Mobile.importContactFromJSON(qrText, name)
                        }
                        loadContacts()
                        Toast.makeText(requireContext(), "$name added", Toast.LENGTH_SHORT).show()
                    } catch (e: Exception) {
                        Toast.makeText(requireContext(), "Import failed: ${e.message}", Toast.LENGTH_LONG).show()
                    }
                }
            }
            .setNegativeButton("Cancel", null)
            .show()
    }

    private fun importContactFromUri(uri: Uri) {
        val inputStream = requireContext().contentResolver.openInputStream(uri) ?: return
        val tempFile = File(requireContext().cacheDir, "contact-import.png")
        tempFile.outputStream().use { inputStream.copyTo(it) }
        inputStream.close()
        val nameInput = EditText(requireContext()).apply {
            hint = "Contact name"
            inputType = android.text.InputType.TYPE_CLASS_TEXT or android.text.InputType.TYPE_TEXT_VARIATION_PERSON_NAME
            maxLines = 1
        }
        AlertDialog.Builder(requireContext())
            .setTitle("Add Contact")
            .setView(nameInput)
            .setPositiveButton("Import") { _, _ ->
                val name = nameInput.text.toString().trim()
                if (name.isEmpty()) {
                    Toast.makeText(requireContext(), "Name is required", Toast.LENGTH_SHORT).show()
                    return@setPositiveButton
                }
                CoroutineScope(Dispatchers.Main).launch {
                    try {
                        withContext(Dispatchers.Default) {
                            mobile.Mobile.importContact(tempFile.absolutePath, name)
                        }
                        loadContacts()
                        Toast.makeText(requireContext(), "$name added", Toast.LENGTH_SHORT).show()
                    } catch (e: Exception) {
                        Toast.makeText(requireContext(), "Import failed: ${e.message}", Toast.LENGTH_LONG).show()
                    }
                }
            }
            .setNegativeButton("Cancel", null)
            .show()
    }

    private fun connectToNode() {
        setProgress(true)
        CoroutineScope(Dispatchers.Main).launch {
            try {
                val raw: String = withContext(Dispatchers.Default) { mobile.Mobile.connectNode() }
                val status = JSONObject(raw)
                connected = true
                connectButton.text = "Check Messages"
                connectButton.setOnClickListener { checkMessages() }
                statusLabel.text = "Node ${status.getInt("node_id")} · v${status.getString("firmware_version")}"
                setProgress(false)
                startAutoSync()
            } catch (e: Exception) {
                setProgress(false)
                statusLabel.text = e.message ?: "Connection failed"
            }
        }
    }

    private fun startAutoSync() {
        autoSyncJob?.cancel()
        autoSyncJob = CoroutineScope(Dispatchers.Main).launch {
            while (isAdded && connected) {
                if (!isAdded) break
                try {
                    val raw: String = withContext(Dispatchers.Default) { mobile.Mobile.checkMessages() }
                    val result = JSONObject(raw)
                    val recv = result.optInt("received", 0)
                    val del = result.optInt("deliveries_confirmed", 0)
                    if (recv > 0 || del > 0) {
                        withContext(Dispatchers.Main) {
                            statusLabel.text = "Auto-sync: $recv received, $del delivered"
                        }
                    }
                } catch (_: Exception) {
                }
                delay(3000L)
            }
        }
    }

    private fun checkMessages() {
        if (!connected) return
        setProgress(true)
        syncJob?.cancel()
        syncJob = CoroutineScope(Dispatchers.Main).launch {
            try {
                val raw: String = withContext(Dispatchers.Default) { mobile.Mobile.checkMessages() }
                val result = JSONObject(raw)
                val recv = result.optInt("received", 0)
                val del = result.optInt("deliveries_confirmed", 0)
                setProgress(false)
                Toast.makeText(requireContext(), "$recv received, $del delivered", Toast.LENGTH_SHORT).show()
                statusLabel.text = "Node connected · last sync: $recv msgs"
            } catch (e: Exception) {
                setProgress(false)
                statusLabel.text = e.message ?: "Sync failed"
                if (e.message?.contains("not connected") == true) {
                    connected = false
                    connectButton.text = "Connect to Node"
                    connectButton.setOnClickListener { connectToNode() }
                }
            }
        }
    }

    private fun showMyQr() {
        val qrFile = File(requireContext().cacheDir, "my-contact-qr.png")
        CoroutineScope(Dispatchers.Main).launch {
            try {
                withContext(Dispatchers.Default) { mobile.Mobile.writeMyQRImage(qrFile.absolutePath) }
                val bitmap = BitmapFactory.decodeFile(qrFile.absolutePath)
                val imageView = ImageView(requireContext()).apply {
                    setImageBitmap(bitmap)
                    setPadding(32, 32, 32, 32)
                }
                val hint = TextView(requireContext()).apply {
                    text = "Share this QR with the other user."
                    setPadding(32, 0, 32, 24)
                    textSize = 13f
                    setTextColor(0xFF666666.toInt())
                }
                val layout = LinearLayout(requireContext())
                layout.orientation = LinearLayout.VERTICAL
                layout.addView(imageView)
                layout.addView(hint)
                AlertDialog.Builder(requireContext())
                    .setTitle("My Contact QR")
                    .setView(layout)
                    .setPositiveButton("Save") { _, _ -> saveQrToGallery(qrFile) }
                    .setNegativeButton("Close", null)
                    .show()
            } catch (e: Exception) {
                Toast.makeText(requireContext(), "QR failed: ${e.message}", Toast.LENGTH_LONG).show()
            }
        }
    }

    private fun saveQrToGallery(file: File) {
        val name = "mesh-contact-${mobile.Mobile.myIdentity().takeLast(8)}.png"
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val values = ContentValues().apply {
                put(MediaStore.Images.Media.DISPLAY_NAME, name)
                put(MediaStore.Images.Media.MIME_TYPE, "image/png")
                put(MediaStore.Images.Media.RELATIVE_PATH, "Pictures/Mesh")
            }
            requireContext().contentResolver.insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, values)?.let { uri ->
                requireContext().contentResolver.openOutputStream(uri)?.use { it.write(file.readBytes()) }
            }
        } else {
            val dest = File(Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_PICTURES), "Mesh/$name")
            dest.parentFile?.mkdirs()
            file.copyTo(dest, overwrite = true)
        }
        Toast.makeText(requireContext(), "QR saved", Toast.LENGTH_SHORT).show()
    }

    private fun loadContacts() {
        CoroutineScope(Dispatchers.Main).launch {
            try {
                val raw: String = withContext(Dispatchers.Default) { mobile.Mobile.contactsJSON() }
                val array = JSONArray(raw ?: "[]")
                val contacts = (0 until array.length()).map { i ->
                    val obj = array.getJSONObject(i)
                    ContactItem(obj.getString("user_hash"), obj.getString("name"), "", 0L)
                }
                emptyHint.visibility = if (contacts.isEmpty()) View.VISIBLE else View.GONE
                contactList.adapter = ContactAdapter(contacts) { c ->
                    (activity as? MainActivity)?.openConversation(c.userHash, c.name)
                }
            } catch (_: Exception) {
                statusLabel.text = "Unable to load contacts"
            }
        }
    }

    private fun setProgress(inProgress: Boolean) {
        progressBar.visibility = if (inProgress) View.VISIBLE else View.GONE
        connectButton.isEnabled = !inProgress
        addContactButton.isEnabled = !inProgress
        myQrButton.isEnabled = !inProgress
    }
}

data class ContactItem(val userHash: String, val name: String, val lastMessage: String, val lastTime: Long)

class ContactAdapter(
    private val contacts: List<ContactItem>,
    private val onClick: (ContactItem) -> Unit
) : RecyclerView.Adapter<ContactAdapter.ViewHolder>() {

    class ViewHolder(itemView: View) : RecyclerView.ViewHolder(itemView) {
        val avatarText: TextView = itemView.findViewById(R.id.contact_avatar)
        val nameText: TextView = itemView.findViewById(R.id.contact_name)
        val lastMessageText: TextView = itemView.findViewById(R.id.contact_last_message)
        val timeText: TextView = itemView.findViewById(R.id.contact_time)
    }

    override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): ViewHolder {
        return ViewHolder(LayoutInflater.from(parent.context).inflate(R.layout.item_contact, parent, false))
    }

    override fun onBindViewHolder(holder: ViewHolder, position: Int) {
        val c = contacts[position]
        holder.avatarText.text = c.name.take(1).uppercase()
        holder.nameText.text = c.name
        holder.lastMessageText.text = c.lastMessage.ifEmpty { "No messages yet" }
        holder.timeText.text = if (c.lastTime > 0)
            SimpleDateFormat("HH:mm", Locale.getDefault()).format(java.util.Date(c.lastTime))
        else ""
        holder.itemView.setOnClickListener { onClick(c) }
    }

    override fun getItemCount() = contacts.size
}
