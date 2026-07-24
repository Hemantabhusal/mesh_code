package np.edu.ioe.mesh.ui

import android.os.Bundle
import android.view.LayoutInflater
import android.view.View
import android.view.ViewGroup
import android.widget.*
import androidx.fragment.app.Fragment
import androidx.recyclerview.widget.LinearLayoutManager
import androidx.recyclerview.widget.RecyclerView
import kotlinx.coroutines.*
import org.json.JSONArray
import org.json.JSONObject

class ConversationListFragment : Fragment() {

    private lateinit var contactList: RecyclerView
    private lateinit var identityLabel: TextView
    private lateinit var statusLabel: TextView
    private lateinit var connectButton: Button
    private lateinit var progressBar: ProgressBar
    private var connected = false

    override fun onCreateView(
        inflater: LayoutInflater,
        container: ViewGroup?,
        savedInstanceState: Bundle?
    ): View {
        val view = inflater.inflate(R.layout.fragment_conversation_list, container, false)

        contactList = view.findViewById(R.id.contact_list)
        identityLabel = view.findViewById(R.id.identity_label)
        statusLabel = view.findViewById(R.id.connection_status)
        connectButton = view.findViewById(R.id.connect_button)
        progressBar = view.findViewById(R.id.connection_progress)

        contactList.layoutManager = LinearLayoutManager(requireContext())

        identityLabel.text = try {
            "ID: ${mobile.Mesh.myIdentity()}"
        } catch (_: Exception) {
            "ID: —"
        }

        connectButton.setOnClickListener { connectToNode() }
        loadContacts()
        return view
    }

    private fun connectToNode() {
        setProgress(true)
        CoroutineScope(Dispatchers.Main).launch {
            try {
                val raw = withContext(Dispatchers.Default) {
                    mobile.Mesh.connectNode()
                }
                val status = JSONObject(raw)
                connected = true
                statusLabel.text = "Node ${status.getInt("node_id")} · v${status.getString("firmware_version")}"
                connectButton.text = "Check Messages"
                connectButton.setOnClickListener { checkMessages() }
                setProgress(false)
            } catch (e: Exception) {
                setProgress(false)
                statusLabel.text = e.message ?: "Connection failed"
            }
        }
    }

    private fun checkMessages() {
        if (!connected) return
        setProgress(true)
        CoroutineScope(Dispatchers.Main).launch {
            try {
                val raw = withContext(Dispatchers.Default) {
                    mobile.Mesh.checkMessages()
                }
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

    private fun loadContacts() {
        CoroutineScope(Dispatchers.Main).launch {
            try {
                val raw = withContext(Dispatchers.Default) {
                    mobile.Mesh.contactsJSON()
                }
                val array = JSONArray(raw ?: "[]")
                val contacts = (0 until array.length()).map { i ->
                    val obj = array.getJSONObject(i)
                    ContactItem(
                        obj.getString("user_hash"),
                        obj.getString("name")
                    )
                }
                val adapter = ContactAdapter(contacts) { contact ->
                    (activity as? MainActivity)?.openConversation(contact.userHash, contact.name)
                }
                contactList.adapter = adapter
            } catch (_: Exception) {
                statusLabel.text = "Unable to load contacts"
            }
        }
    }

    private fun setProgress(inProgress: Boolean) {
        progressBar.visibility = if (inProgress) View.VISIBLE else View.GONE
        connectButton.isEnabled = !inProgress
    }
}

data class ContactItem(
    val userHash: String,
    val name: String
)

class ContactAdapter(
    private val contacts: List<ContactItem>,
    private val onClick: (ContactItem) -> Unit
) : RecyclerView.Adapter<ContactAdapter.ViewHolder>() {

    class ViewHolder(itemView: View) : RecyclerView.ViewHolder(itemView) {
        val nameText: TextView = itemView.findViewById(R.id.contact_name)
        val hashText: TextView = itemView.findViewById(R.id.contact_hash)
    }

    override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): ViewHolder {
        val view = LayoutInflater.from(parent.context)
            .inflate(R.layout.item_contact, parent, false)
        return ViewHolder(view)
    }

    override fun onBindViewHolder(holder: ViewHolder, position: Int) {
        val contact = contacts[position]
        holder.nameText.text = contact.name
        holder.hashText.text = contact.userHash.takeLast(8)
        holder.itemView.setOnClickListener { onClick(contact) }
    }

    override fun getItemCount() = contacts.size
}
