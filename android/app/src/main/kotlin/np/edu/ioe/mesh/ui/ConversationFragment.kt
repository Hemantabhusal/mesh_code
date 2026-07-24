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

class ConversationFragment : Fragment() {

    private lateinit var messageList: RecyclerView
    private lateinit var composer: EditText
    private lateinit var sendButton: Button
    private lateinit var checkButton: Button
    private lateinit var statusLabel: TextView
    private lateinit var progressBar: ProgressBar
    private lateinit var adapter: MessageAdapter
    private var peerHash: String = ""
    private var peerName: String = ""

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        peerHash = arguments?.getString(ARG_PEER_HASH) ?: ""
        peerName = arguments?.getString(ARG_PEER_NAME) ?: ""
    }

    override fun onCreateView(
        inflater: LayoutInflater,
        container: ViewGroup?,
        savedInstanceState: Bundle?
    ): View {
        val view = inflater.inflate(R.layout.fragment_conversation, container, false)

        messageList = view.findViewById(R.id.message_list)
        composer = view.findViewById(R.id.message_composer)
        sendButton = view.findViewById(R.id.send_button)
        checkButton = view.findViewById(R.id.check_button)
        statusLabel = view.findViewById(R.id.conversation_status)
        progressBar = view.findViewById(R.id.conversation_progress)

        messageList.layoutManager = LinearLayoutManager(requireContext()).apply {
            stackFromEnd = true
        }
        adapter = MessageAdapter(emptyList())
        messageList.adapter = adapter

        sendButton.setOnClickListener { sendMessage() }
        checkButton.setOnClickListener { checkMessages() }
        loadMessages()
        return view
    }

    private fun sendMessage() {
        val body = composer.text.toString().trim()
        if (body.isEmpty()) return

        setProgress(true, "Encrypting...")
        CoroutineScope(Dispatchers.Main).launch {
            try {
                val id = withContext(Dispatchers.Default) {
                    mobile.Mesh.send(peerHash, body)
                }
                composer.text.clear()
                setProgress(false, "Queued on node")
                loadMessages()
            } catch (e: Exception) {
                setProgress(false, "Send failed: ${e.message}")
            }
        }
    }

    private fun checkMessages() {
        setProgress(true, "Checking encrypted messages...")
        CoroutineScope(Dispatchers.Main).launch {
            try {
                val raw = withContext(Dispatchers.Default) {
                    mobile.Mesh.checkMessages()
                }
                val result = org.json.JSONObject(raw)
                val msg = buildString {
                    val r = result.optInt("received", 0)
                    val d = result.optInt("duplicates", 0)
                    val rej = result.optInt("rejected", 0)
                    val ack = result.optInt("acknowledgements_sent", 0)
                    val del = result.optInt("deliveries_confirmed", 0)
                    append("$r received")
                    if (d > 0) append(", $d duplicate")
                    if (rej > 0) append(", $rej rejected")
                    if (ack > 0) append(", $ack ack sent")
                    if (del > 0) append(", $del delivered")
                }
                setProgress(false, msg)
                loadMessages()
            } catch (e: Exception) {
                setProgress(false, "Check failed: ${e.message}")
            }
        }
    }

    private fun loadMessages() {
        CoroutineScope(Dispatchers.Main).launch {
            try {
                val raw = withContext(Dispatchers.Default) {
                    mobile.Mesh.messagesJSON(peerHash)
                }
                val array = JSONArray(raw ?: "[]")
                val messages = (0 until array.length()).map { i ->
                    val obj = array.getJSONObject(i)
                    MessageItem(
                        obj.getString("id"),
                        obj.getString("direction"),
                        obj.getString("body"),
                        obj.getString("state"),
                        obj.getLong("timestamp")
                    )
                }
                adapter.updateMessages(messages)
                messageList.scrollToPosition(messages.size - 1)
            } catch (e: Exception) {
                statusLabel.text = e.message
            }
        }
    }

    private fun setProgress(inProgress: Boolean, msg: String) {
        progressBar.visibility = if (inProgress) View.VISIBLE else View.GONE
        sendButton.isEnabled = !inProgress
        checkButton.isEnabled = !inProgress
        statusLabel.text = msg
    }

    override fun onResume() {
        super.onResume()
        activity?.title = peerName
    }

    companion object {
        private const val ARG_PEER_HASH = "peer_hash"
        private const val ARG_PEER_NAME = "peer_name"

        fun newInstance(peerHash: String, peerName: String): ConversationFragment {
            return ConversationFragment().apply {
                arguments = Bundle().apply {
                    putString(ARG_PEER_HASH, peerHash)
                    putString(ARG_PEER_NAME, peerName)
                }
            }
        }
    }
}

data class MessageItem(
    val id: String,
    val direction: String,
    val body: String,
    val state: String,
    val timestamp: Long
)

class MessageAdapter(
    private var messages: List<MessageItem>
) : RecyclerView.Adapter<MessageAdapter.ViewHolder>() {

    class ViewHolder(itemView: View) : RecyclerView.ViewHolder(itemView) {
        val bodyText: TextView = itemView.findViewById(R.id.message_body)
        val stateText: TextView = itemView.findViewById(R.id.message_state)
    }

    override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): ViewHolder {
        val layout = when (viewType) {
            VIEW_TYPE_INCOMING -> R.layout.item_message_incoming
            else -> R.layout.item_message_outgoing
        }
        val view = LayoutInflater.from(parent.context).inflate(layout, parent, false)
        return ViewHolder(view)
    }

    override fun onBindViewHolder(holder: ViewHolder, position: Int) {
        val msg = messages[position]
        holder.bodyText.text = msg.body
        val label = formatState(msg.state)
        val time = if (msg.timestamp > 0) {
            val date = java.util.Date(msg.timestamp)
            java.text.SimpleDateFormat("HH:mm", java.util.Locale.getDefault()).format(date)
        } else ""
        holder.stateText.text = if (time.isNotEmpty()) "$label · $time" else label
    }

    override fun getItemViewType(position: Int): Int {
        return if (messages[position].direction == "incoming") VIEW_TYPE_INCOMING
        else VIEW_TYPE_OUTGOING
    }

    override fun getItemCount() = messages.size

    fun updateMessages(newMessages: List<MessageItem>) {
        messages = newMessages
        notifyDataSetChanged()
    }

    private fun formatState(state: String): String = when (state) {
        "submitting" -> "Submitting"
        "queued_on_node" -> "Queued on node"
        "transmitting" -> "Transmitting"
        "waiting_ack" -> "Waiting for ACK"
        "delivered" -> "Delivered"
        "received" -> "Received"
        "failed" -> "Failed"
        "expired" -> "Expired"
        else -> state
    }

    companion object {
        const val VIEW_TYPE_INCOMING = 0
        const val VIEW_TYPE_OUTGOING = 1
    }
}
